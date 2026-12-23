---
id: slack-messages-that-need-you
kind: guide
title: The Slack messages that need you
covers:
    - internal/slack/interventions.go
    - internal/slack/improvements.go
    - internal/slack/dm.go
    - internal/slack/decision.go
    - internal/slack/inbound.go
    - internal/slack/mention.go
    - internal/slack/conversation.go
checked_at: b17364ef94d76fdc5cdcffe8a695e53dbd641ae7
built: built
parent: slack
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-07T18:00:00Z
    reason: moved from docs/reporting.md into the guides folder and split in two by reader so each part is under 60 KB, with work item identifiers, dates and UTC times taken out of the running text
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-08T16:47:20.829657Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5689, for document-5689.1 under the automatic approval policy
---
# The Slack messages that need you

Part of: slack

For an operator asking which Slack messages are addressed to them and what to do
with each: findings only a person can act on, the brake's trip, the direct
messages and the one that asks you to decide, who every message waits on next,
and how your replies and @-mentions are read. What the channel says on its own
is in [reporting into Slack](reporting-into-slack.md), and the other reporting
guides are listed in [what comes back to you](README.md).

## A finding that needs your hand

Some of what the roles find is yours alone to act on: a hook that has to go into
`.claude/settings.json`, a credential to renew, a workspace setting, a file the
harness may not write. Six developer reports of that class once sat in the pile
for weeks until a sweep reached them, and the finding that
sweep produced landed on the Lead Product Manager's own checklist, which you saw
when you asked — a month after the first was filed.

So the class is one the harness reads, and **each such finding is said to you
once, directly, tagged by member id** — the communication rule's own test for a
tag, since it is both important and yours — the pass after it is recorded.
[The guide to steps only you can take](../steps-only-you-can-take.md#where-a-finding-that-needs-your-hand-goes) says what
makes one: the Lead Product Manager handling a report, or the architect or the
development manager handling one addressed to it, with `"needs": "operator"` and
a reason from the operator's closed list, a stopped run the
development manager escalated to you with such a reason, and the
batch of recommendations an owning role argued on a recurring pass over the
changes to its documents that you decide — changes to the brief or the goals
that do not say they are consistent with their intent — one message per pass,
listing each proposal with what its owner recommends and why, for you to decide
with `yoyo amendment`. A decision the owner made itself is said afterwards, in
the work's thread, and asks nothing of you. The message says what is
needed, who found it, where it is recorded, and what ends it, so you can go and
read the whole of it:

> @operator This needs your hand: add the PreToolUse hook to
> `.claude/settings.json`; the harness may not write that file. Found by the
> Lead Product Manager, handling the report; recorded in the handling of
> report-9f2c… recorded in chat-91253e0e…, over the developer's report from
> run-4f2a…. Nothing here changes it, and this is not said again —
> `yoyo status` names it until it is done, and a later handling of the report
> records it done. Next: the operator's — only a person can act on this, for a
> file beyond every grant, which only a person may edit; a later handling of the
> report records it done.

It is said once and never again while it stands. The sink marks each finding by
name in its own durable cursors, so a second pass, a restarted sink, and every
poll afterwards send nothing more; `yoyo status` names it under `Needs a human`
until it ends, which is the record that says it is done — the report handled,
the change recorded made, the escalated run decided again or its escalation
ended, every proposal in a batch decided, or the step it asks of you failing its
check while it waits, which sends it back to the role that recorded it with the
reason ([where a finding that needs your hand goes](../steps-only-you-can-take.md#where-a-finding-that-needs-your-hand-goes))
— and the mark is
dropped with it, so the same report handled as yours again later is a second
finding, said once more. An escalated stoppage is read here from the runs and
the triage record alone, without asking the tracker whether the item is still
admitted or parked, or the repository whether the run's change is still there.
So an escalation ended by one of those keeps its mark until the next `yoyo
reconcile` records the ending on the run, and the mark is dropped then. It was
said once either way, and `yoyo status` reads the queue and the repository and
drops it at once. One that ended before the channel said it is not said at all
once the sweep has recorded the ending. A
finding whose report was filed before this channel was turned on is history
like every other record from before the watermark, and is marked without being
said; its moment is the record that made it, so a handling made today of a
month-old report is today's news.

## The brake's trip and its release

The brake's trip is sent to you the same way — directly, tagged, once, the
moment it is recorded — naming what a count did not: each run it counted, with
its item and what stopped it, and the verb that lifts it. It is not yours to
move while the development manager and the harness are working it, and its
closing clause says whose it is; it is the one hold you did not place, so you
are told it happened:

> @operator Intake is held for this product: the harness's own brake placed it
> after 3 run(s) blocked in a row with nothing landing between them, which is
> the configured brake at 3, and the development manager was summoned at … to
> decide what happens to it …; the runs it counted: run <run id> of
> <item id> (<item title>): its reviewer still required repair …;
> run <run id> of <item id> (<item title>):
> check `make test` failed (exit 1) …; run <run id> of <item id>
> (<item title>): ….
> `yoyo release`, or `/release` in the conversation,
> lifts it sooner. Next: the development manager's — …

When the hold is escalated — by her, in its own account of who decided it, or
by the harness at the bound on its loop — it becomes the Lead Product Manager's
to decide, and it is said to you once more, directly and tagged, so you are
told and may release it, and only once for that hold whichever of the two
escalated it and however many times
([one message, not two](reporting-into-slack.md#a-brake-hold-the-harness-escalates)); `yoyo status`
names it once, under `Waiting on the Lead Product Manager`. While a hold stands the [heartbeat](reporting-into-slack.md#reporting-into-slack) says intake is held
every hour, runs in flight or not: a held intake is the one state said over a
run, because the runs are the ones that were already going when the line
stopped, and a free slot idle beside one is exactly the shape a trip once
stood in unseen. The release is said once, naming who lifted it —
`released by the operator, at a terminal (`yoyo release`)`, the conversation and
turn, or the harness and what moved it — read from the release the store
records beside the hold's absence. Your own hold is said to the channel alone,
because you placed it.

## What arrives as a direct message

Almost everything the sink says is posted in the channel and nowhere else, because a
channel is somewhere somebody chooses to look and most of what the harness says
can wait until they do. A direct message is the exception, and it is admitted
only by naming its class — the
[slack-reporting design](../../designs/slack-reporting-design.md) holds the rule, and a
state fitting neither class does not get one:

- **Degraded** — the system is stopped, stale, or choosing nothing over ready
  work: something only a person fixes. The shipped states are the ones
  [reporting into Slack](reporting-into-slack.md) and this guide describe — a session running a build the harness has moved well past, the
  harness having started nothing at all while work was ready, the provider
  holding every role with nothing configured to fail over to, a recurring task
  that has failed before its first turn for two hours (its critical message),
  an item that
  sat claimed with nothing working on it until the harness gave it back, the
  brake having held intake (its trip, once), the brake's hold escalated to
  the Lead Product Manager — by the development manager, or by the harness at
  the bound on its summons-and-probe loop, said to you once for the hold
  whichever it was — and
  **the line choosing
  nothing over ready work**, which is the one state that is
  asked rather than reported and is below. The released claim is a fix rather
  than a request, and it is still in this class:
  the line was quietly degraded for as long as it stood, and a second run for an
  item with nothing accounting for the first is the kind of thing a person has
  to be able to read afterwards.
- **Advisory-once** — a fact addressed to a person that speaks exactly once per
  fact, never repeated and never urgent in presentation. Two states ship in it:
  **a value the project's template has improved that this project never
  edited**, and [**a finding that needs your hand**](#a-finding-that-needs-your-hand),
  which is urgent in what it says and is still said exactly once, because
  `yoyo status` carries it from then on.

The stopped line is [the hourly state](reporting-into-slack.md#the-hourly-line-while-nothing-is-chosen), put to you personally. At the same
moment the channel first says the line has stopped over ready work, the sink
opens a direct message with each person the project granted `direct-work` with
a bound Slack member id — the same people whose thread replies steer the work,
one conversation each — with a brief top line carrying the ask, and the context
with the answers numbered threaded under it. A line said for a promotion
waiting on the forge alone, with nothing ready to pull, is the channel's to
carry and asks nobody. **The reply in that thread
is the decision**: a number takes the option it names, anything else is recorded
in your own words, and either way it lands as one unscoped operational directive
in the record every run consults, carrying what was asked, what you chose, and
what you said. Nothing is carried out on its own — deciding to release intake
records that you decided to, and the switch stays yours. Each person is asked
once per state, because a direct message repeated hourly is what gets an app
muted, and the channel is where the repetition belongs. A reply typed in the
conversation rather than in the ask's thread — which is what tapping a phone
notification opens — records nothing and is told so, and pointed at the ask
where it is still the live one; where it has since cleared it is told that
instead, so nobody is sent to decide about a line that is already moving; and
where the sink could not read which state stands it says so rather than
claiming either. A message there that @-mentions the app is a question, and is
answered as one.
[`docs/guides/slack/slack-steering.md`](../slack/slack-steering.md#deciding-a-stopped-line-from-a-direct-message)
has the whole of it.

The last of those is the comparison
[`yoyo config drift`](../configuration/setup.md#extending-a-built-in-bundle)
prints and `doctor` and `config validate` say as an aside — every one of which is
a command somebody has to run. A harness left running for a fortnight runs none
of them, so a fix the template has since made to a persona sits unheard while the
project goes on without it. So the sink says the same thing: **one direct message
per reading that finds something new**. A reading that finds one improvement
names the setting, what this project holds, and what the template supplies now;
a reading that finds several — the first one on a project many template
revisions behind — says them together, how many and the first few by name, with
`yoyo config drift` holding what each one was and is. That is the bound on the
class: an operator joining a project a dozen revisions behind is sent one message
they can read in a sitting, not a dozen. Nothing is adopted for you and nothing
is waiting on you — the message says the move is nobody's, and it is an offer a
project is entitled to decline forever.

Once means once. Each improvement is marked in the sink's own durable cursors as
it is sent — one mark per value, whether it was said alone or among several — so
a restarted sink, a second sink, and every poll for the rest of the project's
life stay silent about it, and a later reading that finds one more says that one
alone. The mark names the value the template
supplies rather than the setting alone, so a template that improves one setting
again later is a second improvement and is said again; and a mark is dropped once
its improvement is no longer offered — adopted, edited, or superseded — which
keeps the record a statement of what stands rather than a list of everything ever
said. The comparison itself is read once per `--heartbeat` rather than once per
poll, so a sink polling every fifteen seconds reads the configuration hourly and
not four times a minute.

**Questions about an epic's scope** reach you directly only where something
waits on your answer, and `yoyo status` lists each of those as waiting on you:
a piece of a named epic that the Lead Product Manager's answer named you for,
which does not start until you answer, and a document epic mode keeps from
landing. The question about a document is about no work item, so it is posted at
the top of the channel in a thread of its own, headed *A question for the
operator* and the document it is about, and sent to you directly once; the same
holds for any question the harness sends you directly that names no work item.
A question that starts nothing and holds nothing up is not sent to you: whether a
finding the Lead Product Manager admitted belongs in an epic, which the epic
carries on without, and an item outside an epic that could hold up a member,
which waits on the Lead Product Manager first. Those stay in their item's thread
and in the pile she is handed, where your assistant can read them. Once any of
these questions is answered, its thread says so, with the answer, any words
given with it, who gave it and when: `yoyo epic add`, `yoyo epic remove`,
`yoyo epic land` and `yoyo epic keep` are recorded as yours whether you typed them or your
assistant did for you, and the note says exactly that rather than guessing
which, and the Lead Product Manager's handling of the question about an item
outside an epic is said as hers.

All of them need the `im:write` scope the checked-in manifest asks for, and the
ask needs `im:history` and the `message.im` event beside it to read the reply.
A workspace that refuses them costs the direct messages and nothing else: the
provider's hold, the provider nobody is logged into or nobody
can reach, the improvement, the released claim, each finding, and the stopped
line are in the channel either way, and the stall is in the durable
record `yoyo status` reads back.

## Who each message waits on next

Every message ends by saying who it waits on next. A thread is a narrative and a
narrative goes quiet — a run takes an hour, an item sits in the queue overnight,
work routed to a role waits on somebody opening a conversation — and the silence
after the last message reads the same whether somebody is working, somebody is
waiting to be asked, or nobody at all holds the ball. So each message closes on
one clause: `Next: the reviewer's — a verdict on the change.` It is the same
clause whoever is speaking, because who a promotion waits on next is a fact about
the state of the work rather than an opinion a persona has about it, and it is on
every message rather than only the ones that look final — which message turns out
to be a thread's last is not knowable when it is written.

The work that most needed it is the work no run ever touches. An item
[marked for a conversation](../work/choosing-the-work.md#work-a-conversation-carries) is never
selected, so no run reports anything about it, and its thread used to show the run
that could not carry it and then nothing for the rest of the item's life. Three
messages carry that journey now: the item being handed to a role's conversation,
that role's first act on it, and the close that finishes it. The handoff names
which role's conversation, taken from the marker on the item, so the wait between
being handed over and being taken up belongs to somebody by name rather than to
the anonymous role that carries it. Work marked before the marker named a role
still says only that a conversation carries it, because that is all its record
holds and a thread that guessed would name the wrong person. The close is reported
here and nowhere else, because everywhere else the run that landed the work
already says it, and this is the work with no run to say anything.

[`docs/guides/slack/slack-setup.md`](../slack/slack-setup.md) takes you from an empty workspace to
live reporting, and the app it asks you to create is the checked-in manifest
beside it rather than a list of checkboxes to work through by hand.

## When the workspace is down

The sink is an observation, and nothing waits on it: a workspace that is
down delays messages rather than losing them, because the sink reads the same
durable records the commands in the other reporting guides read and catches up from its own cursors when it
returns. The moment its history starts from is written down the first time you
ever run it and never taken again, so time the sink itself spent stopped is a gap
it reads across rather than a gap in what it says. It is also half the reason no
run holds a Slack token — one separate process posts, and the harness builds
every run's environment from an allowlist rather than handing down its own, so
no agent's subprocess tree ever has a credential for your workspace in it, even
where the pair was exported in the shell that started the harness.

## How your replies are read

Replies go the other way, and what a reply is for is read before anything is
written down. An instruction in a work item's thread, from somebody this project
granted `direct-work` with a bound Slack member id, is recorded as a
[directive](../conversation/steering-the-work.md#directives-and-the-work-they-pause) against that item
— the same record `yoyo directive record` writes, with the same pause semantics
and the same resolution, so a run meets it whichever way it arrived. A question
in the same thread — one ending with a question mark — is recorded as nothing
and carried to the Lead Product Manager instead, in the same durable conversation
`yoyo chat` holds; the thread gets a one-line receipt saying it was heard as a
question, and then the Lead Product Manager's answer, in the Lead Product Manager's own
name. A reply that is neither outright is asked back in one line rather than
guessed at. The record used to take everything, and once it took the
operator's question about a phrase in a receipt as a standing instruction and
acknowledged it with the same phrase: a question in the directive record is a
directive nobody gave, and `yoyo directive list` marks any entry that still
applies and reads as one, so the ones recorded before this can be withdrawn. Every reply is
answered in its own thread, tagging whoever wrote it, with what was recorded or
why nothing was; the reply itself is marked with where its directive stands,
recorded and open or settled; and when the record later says the directive was
settled, that is said in the same thread, tagged the same way, and the mark on
the reply moves with it. A project that has granted nobody is steered by nobody.
What a reply may say is in
[`docs/guides/slack/slack-steering.md`](../slack/slack-steering.md#steering-the-work-from-a-thread).

## Messages that @-mention the app

Outside those threads the sink is silent, with two exceptions. The first is a
direct message it opened to ask you something: a reply in that thread is the
decision and is acted on and answered there, and a message typed at the top of
that conversation is answered saying nothing was recorded — see
[what arrives as a direct message](#what-arrives-as-a-direct-message).
The second is that **a message that @-mentions the app is always answered**,
wherever it can see one — at the top of the channel, in a thread it never
opened, or in a direct message with the app outside the thread of an ask, where
it is answered as a question rather than as a decision typed in the wrong place. A question about where things stand
is answered with the same four lines `yoyo status` prints, read from the same
place rather than assembled a second way. Everything else reaches **the Lead Product
Manager**, in the [same durable conversation](../conversation/the-conversation.md) `yoyo chat` holds
rather than in one this channel keeps of its own: a conversation begun at a
terminal carries on in Slack and back, because both are clients of one record.
The answer comes back in the Lead Product Manager's own name, in the thread it was
asked in, and it is held to the same `direct-work` grant a thread reply is —
talking to the Lead Product Manager admits work and spends money, while asking where
things stand tells a reader nothing the channel was not already telling them.

The wait for it is bounded and the failures are said rather than swallowed: a
turn gets ten minutes unless the Lead Product Manager's `time_limits.slack_turn`
says otherwise ([configuration](../configuration/conversations-and-reach.md#how-long-an-agents-turns-and-calls-may-take)),
and the Lead Product Manager being mid-turn with another
client, the wait running out, and a provider out of capacity are each answered
in the thread with what happened. A turn the channel stopped waiting for holds
the conversation until it lands, and the thread says so: `yoyo chat` queues
behind it and continues once it has landed, rather than showing a turn that is
still being written. No directive is recorded from a mention, because a
message at the top of the channel names no item to scope one to — what a mention
changes about the work it changes by speaking to the Lead Product Manager, which is
the Lead Product Manager's own doing and reaches this channel through the ordinary
reporting of its record. Commands are not carried out from here either: a
message that opens with a slash is refused with where to type it, so it costs no
turn. And every message addressed to the app goes into the sink's own log, with
what was asked in it and before the answer is posted, so being heard does not
depend on the workspace carrying the answer. It exists because the alternative
was silence, and a reporting process that answers nothing is indistinguishable
from one that has died.
