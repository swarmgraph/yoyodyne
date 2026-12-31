---
id: slack-steering
kind: guide
title: Talking to the harness from Slack
covers:
    - internal/slack/inbound.go
    - internal/slack/mention.go
    - internal/slack/conversation.go
    - internal/slack/queue.go
    - internal/slack/decision.go
    - internal/slack/dm.go
    - internal/slack/stranger.go
checked_at: d9142b5f047c033ec0e5cd6a38b8f1967c9e5691
built: built
parent: slack
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-31T06:24:34.56667Z
    reason: 'The check after the landing of 3507dc35f8e6 found the guide untrue: while the harness''s state is being moved to the new home, every message to the Lead Product Manager is queued and none is passed on until the move ends, and `yoyo chat` refuses a typed message. Only the passages that said otherwise change.'
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-31T06:24:34.56667Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 173, for document-173.1 under the automatic approval policy
---
# Talking to the harness from Slack

Part of: overview > slack

This guide is for a person who wants to steer the work from Slack rather than
from a terminal: replying in a work item's thread to give an instruction or ask
a question, answering the direct message the app sends when the line has
stopped, @-mentioning the app to ask where things stand or to talk to the Lead
Product Manager, and what happens when somebody the project does not know
writes. Who may do each of these is set up in
[step 4 of setting up Slack reporting](slack-setup.md#4-tell-the-project-where-to-report).

## Steering the work from a thread

An instruction in a work item's thread is a **directive** against that item: the
same record [`yoyo directive record`](../conversation/steering-the-work.md#directives-and-the-work-they-pause)
writes, kept where every run of that item reads it before it starts, before it
resumes, and before it sends a change to its checks. Nothing about the channel
is a second kind of instruction — it is one more way into the record you already
have, which is why steering from a phone is as enforceable as steering from the
terminal the harness is running on.

Reply with what you want done, and it is recorded as an operational directive:
it applies from that moment, with nothing waiting on it.

```text
prefer the smaller change here — don't refactor the store as well
```

**A question is answered, and never recorded.** Every reply is read for what it
is for before anything is written down, and a reply that ends with a question
mark goes to the Lead Product Manager instead of into the record — the same durable
conversation `yoyo chat` holds, which is what *Asking the app directly* below
reaches from the top of the channel. What you see is a one-line receipt saying
it was heard as a question, then the Lead Product Manager's answer in the same
thread, under the Lead Product Manager's own name, tagged to you. The receipt does
not quote your question back: a receipt that answers a question about a phrase
by repeating the phrase is the defect this exists to end. It costs a turn, the
way any message to the Lead Product Manager does, and it is held to the same
`direct-work` grant.

```text
What does 'applies from now on' mean?
Did you restart?
```

The reading is a stated rule rather than a classifier, and it is the directive
record's own — `yoyo directive list` reads its entries by the same rule — so the
channel and the terminal cannot disagree about which sentence is which. A reply
that ends with a question mark is a question. A reply that asks something and
then goes on, or that opens like a question and ends with no mark — *what does
this mean*, *is this done*, *can you make it smaller* — is neither, and gets one
line back asking you to end it with a question mark or say it as an instruction;
nothing is recorded and nothing is asked on your behalf, because either guess is
a real cost. Everything else is an instruction and is recorded exactly as it
always was. A reply that opens with `ambiguous:` or `artifact:` is not read this
way at all: it says what it is for, and `ambiguous: which of the two did you
mean?` is your own question, recorded as one on purpose and pausing the work
until you answer it.

The rule cannot stop work, and the two kinds that do are still yours to state.
It used to be that the record took everything: the operator once asked
in a thread what a phrase in a receipt meant, the reply was recorded as a
standing instruction, and the acknowledgment repeated the phrase they were asking
about. A question in the directive record is a directive nobody gave, and
enforceability presumes there are none — which is why `yoyo directive list` and
`/directives` now mark any entry that still applies and reads as a question, so
the ones recorded before this can be found and withdrawn.

Two kinds pause the work instead, and **you say which**, because a classifier
deciding that a sentence stops work is worse than one that never stops it. Open
the reply with the word, and say what is unresolved — a pause nobody can name a
reason for is a pause nobody can lift:

```text
ambiguous: which of the two publishing behaviours did you mean
artifact: slack-reporting-design whether product threads may carry directives
```

`ambiguous:` is one nobody can act on without deciding something you did not.
`artifact: <name> <what has to be decided>` is one that rewrites a governed
document — the brief, a goal, a design — so work derived from it waits until the
change is decided. Either one stops the item the next time its run reads its directives, without cancelling
anything: the run keeps its claim, its branch, and its worktree.

Lift it by saying how it was settled, in the thread it was said in. **Nothing
here needs an identifier**: the reply settles whatever that item is waiting on,
which is the item the thread is about.

```text
resolve the second one, and say so in the design
```

**What that item is waiting on can be wider than that item.** A directive
recorded against no work item — `yoyo directive record` without `--scope` — is
holding every item in the product, so it is holding this one too, and settling it
from here lifts it everywhere it was stopping work. The answer says so when that
is what happened: *It was holding every item in this product rather than this one
alone, so it is lifted for all of them.* One recorded against several items says
how many it was holding, the same way.

Two cases are refused instead of settled, in a sentence in the same thread: an
item waiting on nothing, and an item waiting on more than one thing — where the
refusal names them by what each is waiting on and how far each one reaches, since
picking one for you would be the channel deciding which of your pauses to lift. To
settle one of several, name it. Any prefix of the identifier that names exactly
one will do, and
`yoyo directive list` at the terminal is where you read it, because no message
posted here carries one:

```text
resolve directive-3f2a the second one, and say so in the design
```

`yoyo directive resolve` settles it at the terminal without a reply at all.

Open the reply with `@developer`, `@reviewer`, `@architect`,
`@development-manager`, or `@product-manager` to record who you told. That is
attribution rather than routing — the record reaches every run of the item
whichever role it names — and a reply that mentions nobody is the Lead Product
Manager's.

Every reply is answered in its own thread, **tagging you**, with the directive as
recorded and what it does to the work — *Recorded, for the Lead Product Manager:
prefer the smaller change here — it applies from now on, and nothing waits on
it.* — or with why nothing was recorded. What that answer says is the whole of
what happened at that moment: there is no other
confirmation, and a reply that stopped work is shown at the top of the channel as
well, because work stopping is what somebody who has opened no threads most needs
to see.

Your own message then carries where that directive stands, as a reaction, so
scrolling back through what you said says which of your replies is still open and
which has been answered without any of them being read:

| Mark | What it means |
| --- | --- |
| :thinking_face: | Recorded, and not settled yet. It goes on as the reply arrives and stays while the directive stands. |
| :white_check_mark: | The directive is answered — carried out, decided, resolved, or withdrawn. It lands when the outcome is said in the thread, not when the directive was written down. |
| :no_entry_sign: | Nothing was recorded. The thread says why. |

The mark is about the directive rather than about the harness having read you:
recording one is not disposing of it, so a directive nobody has settled keeps
saying so however long that takes. Those three are the whole vocabulary, they are
only ever on a reply, and the four status marks are only ever on a thread's
opener, so no message carries both.

**What later becomes of it is said in the same thread, tagging you** — and that
is the moment the mark on your message moves. A directive you asked for from a
thread is remembered against that thread, so when the record says it was settled
— by you at a terminal, in a conversation, by anybody — the settlement and what
it was are said where you asked rather than only where it was typed. A directive
recorded at a terminal has no thread and nobody to tag, so nothing is said about
it here.

An ordinary reply records an operational directive, which pauses nothing and so
has nothing to resolve. What settles one of those is somebody carrying it out,
and the case that reaches most replies is the Lead Product Manager admitting the work
you asked for: the item it admits names your directive, and the directive's own
record is told which item it became. That is what the thread then says back to
you — what became of your reply, in the words whoever carried it out recorded,
not just that you were heard. Like every other message in a thread it names the
work in words, and the directive's own identifier is never posted; `yoyo
directive list` shows what the directive became. So a reply that turned into a
work item stops wearing :thinking_face: at the moment there is something to go
and read.

The check mark says you have an answer, not that your instruction has lapsed.
An operational directive applies from the moment it is recorded and stays
there; carrying it out records what it produced and withdraws nothing, so it is
still listed by `yoyo directive list` as active, with what it became under it.
What ends one is you withdrawing it — `yoyo directive withdraw --by <who>
--reason <why> <id>`, or `/withdraw` in a conversation — which takes it out of
force without deleting it. There is no way to do that from a thread, but a
directive you asked for from a thread and later withdrew is answered there all
the same: one line in that thread, tagging you, saying it was taken back and why
— *The operator took that back, so it no longer applies; what was directed while
it stood stays on the record: recorded in error* — in the voice of the role whose
conversation you withdrew it in, or the harness's own where you did it at a
terminal. A reply still wearing :thinking_face: moves to :white_check_mark: at
that moment, because there is now an answer to read; one that already had the
check mark keeps it. The listing is where a withdrawn one reads as withdrawn.

Seven things are refused, visibly:

- **a reply from somebody without `direct-work`**, or with the grant but no
  `slack_member_id` bound. The list defaults to empty, so a workspace steers
  nothing until you add yourself in
  [step 4](slack-setup.md#4-tell-the-project-where-to-report). A question is held to the same
  grant, since it reaches the Lead Product Manager.
- **a reply that reads as either a question or an instruction**, which is asked
  back in one line rather than guessed at. End it with a question mark to ask,
  or say it as an instruction to record it.
- **a question with nobody to answer it** — a sink started without the Lead Product
  Manager's conversation. Nothing is recorded, and the refusal says to ask at
  `yoyo chat`. A question that arrives while the Lead Product Manager is in the
  middle of another turn is not refused: it is queued behind that turn and
  answered in the thread once the turn ends, or, where the harness's state is
  being moved to the new home by then, once the move has ended.
- **a reply from somebody the `operators` mapping does not name at all**, which
  is refused differently: they are told once in that thread that this app does
  not know them and who to reach out to instead, and everything they say in it
  after that is written to the sink's log and answered with nothing. See *Somebody
  this project does not know* below.
- **a stated kind that says nothing unresolved** — `ambiguous:` on its own, or
  `artifact:` without a document and what to decide about it.
- **a reply in a thread that is not a work item's.** A directive from a thread is
  scoped to the item the thread is about, and one recorded against no item would
  pause the whole product. `yoyo directive record --scope` is how a wider one is
  recorded.
- **a `resolve` reply naming nothing, where the item is waiting on nothing or on
  more than one thing.** Nothing is settled either way, and the thread says which
  of the two it was.

Everything else in a channel is left entirely alone: a message that is not in one
of these threads, a thread this sink never opened, and anything the app itself
posted — with two exceptions: *Asking the app directly* below, which answers and
never records, and a reply in a direct message the sink opened to ask you
something, which is the next section. The last is not a nicety: the sink's own
messages arrive back on the same connection, and reading one as an instruction
would be the harness directing itself.

`yoyo directive list` shows what is recorded whichever way it arrived, and
`yoyo directive resolve` settles one from the terminal. The two surfaces are the
same record.

## Deciding a stopped line from a direct message

The hourly waiting line, described in
[reading the Slack channel](slack-channel.md#what-it-posts), is the one state the sink asks you about rather
than reports. The same moment it first says a line has stopped over ready work
in the channel, it opens a direct message with each person granted `direct-work`
with a bound Slack member id — the same allow-list a thread reply is acted on
by, and nobody else in `operators` — one conversation each, and puts the
decision to them:

> **Nothing is being started, and it is waiting on you.** intake is held, and
> the harness's own brake placed it after runs kept blocking. 4 admitted items
> are ready to pull behind it — reply in this thread to decide.

The context is threaded under that line, with the answers numbered:

> Stopped by: intake is held, and the harness's own brake placed it after runs kept blocking
> Since: <date>T<time>Z
> Ready to pull: 4
>
> Reply with a number:
> 1. release intake so admitted work can be chosen again
> 2. keep intake held; let what is running finish and choose nothing new

What stopped the line is the read model's own sentence — the same one `yoyo
status` prints against the queue and the channel line says — so the ask and the
channel can never disagree about whether the line is stopped or what by. What
the sink adds is the answers, which are its own: one pair per state the
heartbeat repeats (everything held, intake held, a dispatch waiting out the
tracker, a session that cannot read the harness's store, the watch session idle,
no session running), and every state also takes an answer in your own words.

**Your reply in that thread is the decision.** There is no button and nothing to
type at a terminal: a number takes the option it names, and anything else is
recorded in your own words. It does have to be *in the thread* — a conversation
can hold several asks, and the thread is what says which one you are answering.
Answer in the conversation instead, which is what tapping a phone notification
opens, and you are told so: nothing is recorded, and you are never left thinking
you decided something you did not. While the ask is still the live one you are
pointed at it — *the ask about … is above*; once its state has cleared you are
told that instead, and that nothing is waiting on a decision from you now,
because a pointer at a thread about a line that is already moving would send you
to decide something that is over. Where the sink cannot read which state is
standing, it says that rather than either: the ask is named, and so is the fact
that whether it still stands could not be read. A message there that @-mentions
the app is not a misplaced decision — it is answered the way *Asking the app
directly* below describes. Either way a recorded decision lands as one
operational directive in the same record `yoyo directive record` writes and
every run consults — unscoped, because what you were asked about is the whole
line rather than one item — and it carries what was asked, which option you
took, and the words you typed, so somebody reading it weeks later can
reconstruct the decision. The thread answers you by name with which option was
taken and the sentence it stood for — and, as everywhere else here, no
identifier: `yoyo directive list` is where the record is read back.

The two halves of that are worth being plain about. Nothing acts on your answer
by itself: choosing "release intake" records that you decided to, and does not
release intake — the switches stay yours, and a chat message that could throw
them would be a second thing deciding what the harness does. And you are asked
once per state per person, however long it stands: the channel repeats it every
`--heartbeat`, which is a room you scroll, while a direct message repeated hourly
is what gets an app muted.

Each operator is asked separately rather than in one conversation, because a
decision addressed to a room is one everybody can reasonably assume somebody else
is making. Somebody without `direct-work` replying in one of these threads is
told so and nothing is recorded, the same way a channel reply from them is. And
a line said for a promotion waiting on the forge alone, with nothing ready to
pull, asks nobody: nothing is choosing nothing over ready work, so there is no
decision to put, and the channel line carries the count. A
reply into an ask whose state has since cleared is still recorded: a decision
made late is still a decision. And if the workspace refuses the direct message —
an app somebody has never opened, a workspace that does not let its apps message
people — the channel still says the line is stopped, the pass finishes normally,
and the ask is tried again at the next heartbeat.

This needs `im:write` and `im:history` and the `message.im` event, which the
checked-in manifest asks for. An app installed from an older manifest has none of
them: reporting is unaffected and nobody is ever asked, which shows up as the
`the stopped line could not be put to <member>` line in the sink's own log.
Reinstalling from the current manifest is what fixes it.

## Asking the app directly

**@-mention the app and you always get an answer.** Anywhere the sink can see
you — the top of the channel, a thread it never opened, or a direct message with
the app outside the thread of an ask — a message that names the app is answered
where you said it, in a reply hanging from your own message and tagging you. This is the one thing the sink says outside its own threads, and
it exists because the alternative was silence: a question at the top of the
channel had no handler at all, which reads exactly like a sink that has died.

This is for the humans your `operators` mapping names, whatever you granted
them. Somebody with no entry there gets the sentence in *Somebody this project
does not know* below instead of an answer.

Ask where things stand and you get the four lines in full — the same four
[`yoyo status`](../reading-where-things-stand.md) prints, entry by entry, read from the same place
so a channel and a terminal cannot answer one question two ways. You asked, so
you get the detail; the hourly line nobody asked for carries the same four lines
with their queues counted rather than listed:

```text
@yoyodyne what is running?
@yoyodyne status
```

Words like `status`, `sitrep`, `what is running`, `what are you doing`, and
`where do things stand` all ask for it. It costs no turn and no money: the
standing is a derivation the harness already has.

**Everything else goes to the Lead Product Manager**, and comes back in the Lead Product
Manager's own name and face, in the thread you asked in:

```text
@yoyodyne what is missing from the brief?
@yoyodyne put the installer epic ahead of the dashboard
```

With one exception: **the `/` commands are not carried out from here.** `/work`,
`/stop`, `/backlog`, `/refresh` and the rest are your own authority carried out
by the harness rather than anything the Lead Product Manager can do, so a message that
opens with a slash is answered with where to type it — `yoyo chat`, or `yoyo` at
the terminal — and nothing is said to the Lead Product Manager. It costs no turn.
Slack's composer takes a slash you type at the start of a line, but a mention
comes first here, so `@yoyodyne /backlog` reaches the app as a command and is
refused as one rather than read out to the Lead Product Manager as a sentence.

It is the [same conversation](../conversation/the-conversation.md) `yoyo chat` holds, not a second
one this channel keeps. There is one durable conversation per agent and both are
clients of it, so a question you asked at your terminal is answered from your
phone and carried back: the provider session is resumed rather than restarted,
the turns accumulate on one record, and a proposal made in one client is decided
in the other — typing `y` in the channel approves what `yoyo chat` put to you,
exactly as typing it at the terminal would.

Three things follow from it being one conversation whose turns are exclusive.

**The channel holds it only while it is answering.** It opens the conversation
when you ask something and releases it as soon as the answer is in hand — the
same span a `yoyo chat` holds it for, which puts the conversation down whenever
it is waiting at its prompt. So a `yoyo chat` you leave open is never locked out
for longer than one turn, and never locks the channel out at all while it is
idle. Closing a `yoyo chat` changes nothing here: what holds the conversation
is a turn, and a turn ends on its own.

**One at a time, and the rest queued.** A message that arrives while a turn is
running — the channel answering something else, your terminal answering, or the
harness delivering something — is queued rather than refused, and its thread
says so. It is passed on as soon as that turn ends, unless a move of the
harness's state is under way, in the order such messages arrived; the thread is
told when it has been, and the answer follows there as usual. The queue is kept
in the sink's own state directory, so a sink restarted meanwhile delivers it
once it is running again. A queued message the conversation keeps refusing for
some other reason — an exhausted usage limit, say — is tried three times, ten
seconds apart, and then taken off the queue, with the reason said once in its
thread. While another client's turn holds the conversation, the sink checks
every ten seconds whether it has ended.

**While the harness's state is being moved to the new home, nothing is passed
on.** Every message for the Lead Product Manager sent during the move is queued,
whether or not the conversation is free, and its thread says the move is why.
Nothing in the queue is delivered until the move has ended, including a message
that was already waiting behind a turn when the move began. The sink then passes
them on in the order they arrived. Where the sink cannot read whether a move is
under way, it keeps messages queued and says why in its log. Where it cannot
save a message to the queue during a move, the thread says that nothing was said
to the Lead Product Manager, and to send it again after the move. Asking where
things stand is still answered.

**The wait is bounded.** A turn gets ten minutes, or what the Lead Product
Manager's agent sets as `time_limits.slack_turn`
([configuration](../configuration/conversations-and-reach.md#how-long-an-agents-turns-and-calls-may-take)), and then the thread is told what
happened — the wait running out, or the provider's own reason, which for an
exhausted usage limit is that limit in its own words. Nothing hangs silently; a run steered from a conversation can wait on
capacity for hours, and that is a choice you make at a terminal rather than
something a channel does to you.

It is a bound on what *you* wait for rather than a stop signal the turn obeys, so
a turn the channel gave up on may still be working — a provider sleeping out a
usage limit does not hear a cancellation. **Until that turn lands it holds the
conversation, and the thread says so.** A message you send from the channel in
the meantime is answered with the Lead Product Manager being busy. `yoyo chat` is not
refused and does not show you a turn that is still being written: it queues
behind the turn, prints that another process is mid-turn with the Lead Product
Manager and that it is waiting, and continues the same conversation from
wherever that turn got to once it has landed. The exception is a move of the
harness's state to the new home: while that is under way, `yoyo chat` refuses a
message you type and asks you to send it again after the move. `yoyo agent list`
says whether the Lead Product Manager is still mid-turn without waiting on it,
so that is the reading to take before deciding whether the wait is worth sitting
through.

**Who may.** Talking to the Lead Product Manager admits work, reorders the queue, and
spends your money, so it is held to the same `direct-work` grant a thread reply
is. Somebody your mapping names and granted nothing still gets the four lines —
those are already in this channel — and is told which grant they are missing for
anything else.

Two things it is not. **A mention still records no directive**: what it does is
speak to the Lead Product Manager, and a question at the top of the channel — where
there is no item to scope a directive to — is answered rather than refused.
Nothing said to the app is lost either: the sink's own log gets a line for every
message addressed to it, with what was asked in it, written before the answer
goes out, so a question the workspace would not let it answer still leaves a
record that somebody asked. And **the standing discloses nothing**: those four
lines are already posted to this channel by the heartbeat, so that answer tells a
reader nothing the channel was not already telling them.

What the Lead Product Manager does while it answers — work it admits, an item it
reprioritizes, a question it puts to another role — reaches this channel the way
it always has, through the ordinary reporting of the conversation's own record.
The answer in your thread is the prose; the rest is the channel's normal traffic
rather than a second account of it.

A message that does not name the app is still left entirely alone, which is what
keeps a reporting channel a reporting channel rather than a participant in
everybody's conversation.

## Somebody this project does not know

A channel has other people in it. Somebody whose Slack member id is bound to
nobody in your [`operators`](../configuration/agents.md#operators) mapping is told so,
once, in the words:

```text
I don't know you. Please reach out to mason-bryant if you need something.
```

The names are the entries in your mapping, said the way the mapping files them
rather than as Slack mentions — so telling one person who to ask does not notify
everybody in it. It is said in the two places the app is spoken to at all: a
thread this sink opened, and a message that @-mentions the app anywhere it can
see.

**Once per thread, and no more.** The next thing the same person says in that
thread is written to the sink's own log — with what they said, so you can see
who wanted what — and answered with nothing. An app that can be made to talk by
repeating yourself is one you would turn off, and this channel is a report on
your work rather than a conversation with the workspace.

Three things follow from that, worth knowing before somebody asks you about
them:

- **The mark, not the sentence, is what a second attempt gets.** Nothing is
  posted, so a person watching the channel sees one refusal in a thread however
  many times it was tried.
- **It survives a restart.** The thread is remembered in the sink's own state
  beside the cursors, so a sink restarted overnight does not greet the same
  person again in the morning.
- **A mapping that names nobody says this to nobody.** There is no boundary to
  be outside of, and nobody to name as a contact, so a workspace that has not
  filled the mapping in behaves exactly as it did before: every mention is
  answered, and a reply that would steer is refused for the grant it is missing.

If a colleague is getting this and should not be, they need an entry in
`operators` — a `slack_member_id` and nothing else is enough to be recognized,
and granting them `direct-work` is the separate decision that lets them steer.
