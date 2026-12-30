---
id: how-fresh-the-picture-is
kind: guide
title: How fresh the conversation's picture is, and how to refresh it
covers:
    - internal/chat
    - internal/contextbundle
    - internal/backend
checked_at: 05873d5efb9b8eb2d99bc251f31bb0408c57d626
built: built
parent: conversations
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-06T23:30:00Z
    reason: moved from docs/conversation.md into the guides folder and split by reader, so no file is over about 60 KB
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-08T15:37:38.763092Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5671, for document-5671.1 under the automatic approval policy
---
# How fresh the conversation's picture is, and how to refresh it

Part of: overview > conversations

For an operator who wonders whether a conversation knows about what landed since
it opened. It answers how old the picture a role reasons from may be, when the
harness reads it again, how `/refresh` works, and how a long session is kept
under the size a provider accepts.

The specifications and tracker the Lead Product Manager reads are gathered once,
for a conversation's first turn, and sent on that turn only. Every later turn resumes a
provider session that already holds them, so re-sending would pay to restate what
it was already told. The consequence is worth knowing before it surprises you:
**a resumed conversation keeps the snapshot it opened with.** Change a
specification, and a conversation started beforehand will still describe the old
one, confidently, because that is genuinely the evidence it has.

**What a resumed turn reads.** Opening a conversation reads nothing of the
product. A `yoyo chat --message`, a Slack delivery, or a recurring turn that
continues its own session resumes a session that already holds a picture, so
before it is answered the harness takes only the freshness measurement described
below: what the target branch and the tracker have done since the picture was
taken. It does not list the tracker, read the development manager's list of
stopped work, or put together the product context. The whole picture is
gathered only where the turn carries it: a conversation's first turn, a
recurring turn starting a session of its own, a turn rebuilt for a provider
holding no session, a compacted session, and a re-read past the threshold or
asked for with `/refresh`. A conversation opened and not yet spoken to says
`no context gathered yet; the first message gathers it and carries it.` on its
freshness line, and what that first gathering could not read is printed as a
warning when the message is sent.

So the conversation says so itself, on one line, as it opens and as it resumes:

```text
context gathered 2h ago at 6b069347e3f4; 14 commits and 3 tracker changes since. /refresh reads what moved into this conversation.
```

Freshness is a comparison rather than a timestamp. The picture records when it
was assembled and what commit the repository was on, both durably, so the
process that resumes a conversation can say how old it is without having been the
one that briefed it. The commit is named on the line because the age alone
cannot be checked: a line saying the picture is two hours old and fourteen
landings behind reads the same whether the picture is advancing or stuck, and a
commit that changes between two of these lines is a refresh having landed. A
repository that would not say what it was on leaves the clause out rather than
printing a commit nobody established. What has moved since is two cheap questions: what `HEAD`
holds that the picture did not, and what the tracker wrote into its own
interactions log after the picture was taken. Either comparison can fail — an
unrecorded commit, a repository that will not answer — and a comparison that
could not be made is reported as unknown rather than counted as nothing, because
"0 commits" from a broken comparison is the same confident staleness this exists
to end. The tracker's log is an export rather than its live state, so the count
is a floor on what has moved; a log a tracker has never exported, and one too
large to read to the end, are both reported as unknown rather than as unchanged,
because a truncated comparison that answered "nothing moved" would be the same
false confidence in a smaller place. A one-shot `--message` says the same line on
stderr, where it cannot disturb the reply on stdout or the `--json` document.
Where the commits are past the threshold below, the line says so and what
follows from it — `That is past the 20 landings this project allows, so the next
reply re-reads it first; /refresh reads it now.` — so nothing on it is left for
you to decide that the next reply decides anyway.

`/refresh` re-reads the repository and the tracker into the running
conversation. It discards nothing: what has been said stays said, and the new
picture reaches the Lead Product Manager on your next message, framed as evidence
with an account of what moved, so it reconciles what it believed rather than
having it swapped underneath. The transcript says the refresh happened, the
conversation's own log records it, and the durable record moves to the new
picture as it is read while also saying the picture is still owed, and which
picture the agent last received, until a turn has actually carried it — a
refresh nobody was told about never reads as one that landed.

**A refresh carries what moved, not the whole picture.** The agent's session
already holds the picture it was last given, and it keeps everything it is ever
sent, so a refresh that sent the whole picture again added the whole picture to
the session again. So the text of the last delivered picture is kept beside the
record, and a refresh is delivered as the sections that differ from it: the
changed lines of a document or listing both pictures carry, with a line or two
around them to show where they sit, a section that is new in full, and a section
that is gone by name. Every section not named is as the agent was last given it,
and the framing tells it so. The turn after a refresh is as large as what moved
rather than as large as the product. A conversation that has nothing to compare
against — one begun before the text was kept — gets the whole picture once, and
changes after that; and a turn rebuilt for a provider holding no session, or
for a compacted session, is given the new picture instead of the changes,
since changes mean nothing to a provider that never held what they changed. The
turn then carries only a short note saying the picture in front of it is the
re-read, so the picture is sent once rather than once and again as changes.

**A session too far behind is started afresh rather than sent what moved.**
Before a turn you open that owes a refresh is sent, the harness compares what
it would carry — the changes, or the whole picture where that is smaller —
with the picture a rebuilt conversation starts from (described below). Where
the changes are larger, resuming the old session costs more than starting a
new one, so the turn is compacted exactly as a session over its size budget
is: a role that keeps memory is given its save turn first, and the turn is then
served in a fresh session rebuilt from the record. The `session.compacted`
event gives the reason as `picture_moved`, with the size of the changes
(`changes_bytes`) and of the rebuild's picture (`rebuild_picture_bytes`). Where
the changes are smaller, the turn resumes and carries them, as above. There is
no threshold to set: the two sizes are compared as they are. A conversation
that mostly runs recurring turns, whose session last received a picture weeks
ago, meets this on its next turn you open.

**A rebuilt turn records the picture it carried.** After a turn served in a
fresh session rebuilt from the record succeeds — for a provider holding no
session, a compaction, or a picture too far behind — what is kept as the
picture the agent last received is the picture that rebuild actually carried:
the product intent, the directory indexes, the work items and the docket, with
the other documents listed, shortened further where the rebuild had to be. The
record says it is kept in that form (`delivered_picture_form` is `rebuilt`),
whether or not the turn carried a refresh. A later refresh is then measured in
the same form: the new picture is cut to what a rebuild starts from before the
two are compared, so the changes name what moved in what the session holds and
never documents it only saw listed. A turn that resumes and carries those
changes keeps the new picture in the same form. A first turn and any other
resumed turn keep the whole picture, and a record kept before the form was
recorded is read as the whole picture.

**A rebuilt conversation starts small.** A conversation rebuilt from its
record — for a provider holding no session, or because its session was
compacted — starts from what a recurring turn starts from: the product intent,
the directory indexes, the work items and the docket whole, with every other
document (designs, decision records, invariants, shipped documentation and the
command help) left out and listed at the picture's end, under "Left out of what
a rebuilt conversation starts from", with how to read each one. The role reads
the documents it needs when it needs them, as a recurring turn does. A
conversation's first turn is unchanged and carries the whole picture.

**A session is compacted before it outgrows the request.** Smaller turns slow a
session's growth without bounding it, and the provider's own compaction triggers
on its token count rather than on the request ceiling — and sends the whole session to do it, so a session past the ceiling cannot even be compacted. So the harness measures each provider session
itself, as the bytes of every prompt it sent the session, every reply it got
back, and every result the session's own tool calls returned, and records the measure on the conversation beside the budget it is held
to (`provider_session_bytes` and `provider_session_budget_bytes`, and
`session_bytes` and `session_budget_bytes` in `--json` evidence). The budget is
8 MiB, a quarter of the 32 MB ceiling, because the provider's request carries
framing, encoding, and reasoning the harness never sees. Before a turn that would
take the session past it, a role that keeps memory receives the save turn
[described above](the-other-agents.md#what-the-management-roles-remember), on the old session.
After its memory writes are attempted, the waiting turn is sent without the
session: the conversation is rebuilt
from its record in front of the turn, exactly as for a provider holding no
session, and the provider's answer starts a new session the measure starts again
from. That is recorded as a `session.compacted` event naming the old session,
its size, and the budget. One turn may carry at most 4 MiB of input, the
role's instructions included, and a rebuild that would take the turn past that
is made smaller rather than refused: what is left of the picture — the product
intent and the directory indexes — gives way first, and only where its fixed
sections and the standing goals alone still do not fit does what has been said
give way too, oldest first. The rebuild says it was shortened and lists each section that gave way
with how to read it in full, and the `session.compacted` event records the
picture's size before and after and the sections that gave way. Only the
request is shortened: the conversation's record, the role's memories, its held
and waiting documents, undecided proposals and unanswered questions are kept as
they were. A turn that carries the whole picture in its own message — a
conversation's first turn, or a refresh with nothing earlier to compare
against — has that picture shortened the same way when the turn would be past
the limit. A rebuild that still cannot be made — the record cannot be read, or
what never gives way is past the limit on its own — is recorded as
`session.compaction_failed` and the turn is not sent, and the error says so;
it is not a provider refusal, so nothing waits and asks again. A turn refused
because it is too large to send even shortened is also kept on the
conversation's record, and `yoyo status` and the dashboard list the
conversation as stopped, a `conversation-turn-too-large` problem naming the
role, how many turns were refused since when, and the sizes, until a turn is
served. A session recorded
before the harness measured sessions is compacted on its next turn, since
nobody knows how large it is.

**A request too large for the provider is shortened, and refused only as a last
resort.** Before a turn is sent, the harness measures what it will send against
the provider's limit and, where a rebuilt session is over it, leaves out the
oldest earlier messages first, telling the role how many were left out; the
role's instructions, its memories and the current turn are kept whole. A
provider that still refuses the request for its size is asked once more with a
shorter rebuild, and a second refusal for size ends that turn. Where even the
parts that are never left out are over the limit, the turn is refused before the
provider is started, naming the size of each part.

**A recurring turn starts a provider session of its own.** Everything above
is about a turn the operator opens, which resumes the conversation's session
and is unchanged. A turn a [recurring task](../configuration/recurring-tasks.md)
takes does not resume it. Each one starts a fresh provider session, built from
the role's instructions, persona and remit, its saved memories, the product
briefing, what the previous recurring turn said, and the turn's own message.
Nothing else said in the conversation is carried, and the conversation stays
the record: every turn is still written to its event log. The rounds after the
first, where the harness hands back what the role asked for, and the one
request for a missing closing report, continue the session that turn started.
While the recurring turn runs, the conversation's own session is set aside on
the record (`session_aside_for_pass`). It is put back when the turn ends, so
the next turn you open resumes the session it always has. If the process dies
mid-turn, the next process to open the conversation puts it back. The briefing
it starts from is read from the repository and the tracker for that turn, even
where a re-read an earlier turn took is waiting: that re-read can be within the
landing threshold and still hours old in the tracker, since the threshold counts
commits and not tracker writes, so a work-item listing handed over from it would
say "relevant goals: none recorded" for goals recorded since. The new read
replaces the waiting one. The picture
the recurring turn carried went to its own session, so it is not recorded as
the one the conversation's session last received, and a refresh it carried is
still given to your next turn — as changes, or in a fresh session where the
changes are larger than a rebuild, as described above. What it starts from is held to a
third of the serving provider's context window, at about four bytes a token,
so the rest is left for the turn's own work; a start over that is refused before
the provider is asked, and the error names the size of each part.

**What one recurring turn said reaches the next.** The role's memory holds its
judgment, and the previous turn's account holds what it did and what it said it
would do next. The harness keeps that account on the conversation record
(`pass_carried_forward`, at most 24 KiB, keeping the end of a longer one) and
gives it to the next recurring turn. It is also given once to the next turn
you open, since the session that turn resumes never saw it.

**The harness refreshes on its own past a threshold.** A line you have to act on is a line somebody eventually reads past. So before every reply — every one, the first included —
the harness measures how far the picture has fallen behind the target branch,
in landings rather than hours, and writes the answer to the conversation's log
as a `context.measured` event: when the picture was gathered, against which
commit, how many landings and tracker changes since, the threshold, what
was done about it, and what the turn read beside the measurement, as `read`:
`briefing` for a turn carrying a whole picture gathered for it, `re-read` for
one carrying a re-read, and `measurement` for a resumed turn that read nothing
else. A turn rebuilt or compacted after that measurement gathers its picture
then, once, for the rebuild. Past the threshold — `conversation.refresh_after_landings`,
20 unless [you set it](../configuration/conversations-and-reach.md#how-far-behind-a-conversations-picture-may-fall)
— the harness re-reads the repository and the tracker before the turn is
answered, exactly as `/refresh` does and with the same framing to the role, and
the transcript and `--json` (`picture`) tell you afterwards:

```text
[picture] 41 landings behind the target branch, past the 20 this project allows; the harness re-read the repository and the tracker before answering, and nothing said here was discarded. The picture moved from a1a1a1a1a1a1 to b2b2b2b2b2b2.
```

The pair of commits is the point of that last sentence, and `/refresh` says the
same pair its own way. A refresh that landed moves the picture from one commit
to another, and the commit the freshness line carries on the next message is
the one it moved to; a re-read that changed nothing is a claim you would
otherwise have to take on trust.

**A re-read outlives the turn it was taken for.** Both kinds — yours and the
harness's — are written to the conversation's durable record before the turn
that would carry them is asked: which picture is waiting and the commit it was
read against, with the text of it kept beside the record. So a turn that fails
leaves the picture advanced rather than throwing the re-read away, and the next
process delivers what was already read instead of walking the repository and the
tracker again from the same old commit. The `context.measured` event says which
of the two happened — a picture read for this turn, or one carried from a
refresh a failed turn left — because the two cost different things, and the
freshness line says so too rather than sending you to spend a second re-read on
a picture already in hand:

```text
context gathered 3h ago at a1a1a1a1a1a1; a re-read taken 12m ago at b2b2b2b2b2b2 is waiting, and is delivered with the next thing said to the agent.
```

Where the re-read cannot be made — the tracker is locked, the repository will
not answer — the reply is still given, and it says in its own text, ahead of
whatever the role goes on to say, how many landings old the picture it was
answered from is and why it could not be brought current. The role is told the
same thing in its turn and asked to say which of its claims rest on the old
picture; the sentence in the reply is the harness's, so it is there whatever the
role chose to say. An age the repository would not give at all — a conversation
recorded before commits were, a `git` that fails — is stated the same way rather
than read as current, and a `/refresh` that lands is what clears it.

The threshold is a number about your project's pace and not a switch: it may
not be zero, it may not be more than 200, and no value turns the measurement,
the re-read, or the statement off. A picture within it is answered from as it
stands, with nothing said and the age still on the record.

It is not a cost control, and tuning it as one is a mistake this project has
already made once. Set the threshold for how old you are willing for the advice
to be, and look at the recurring-task intervals for the money.

It was never frozen entirely. Every turn carries what you did through the
harness since the last reply — the runs you started, stopped, and redirected —
so `/work`, `/stop`, and `/redirect` reach a resumed conversation, and reading an
item, surveying the open queue, and acting on any item all go to the tracker as it
stands rather than to that opening snapshot. A management role can also
[read one repository path](the-other-agents.md#reading-the-repository-at-a-recorded-commit) at the
commit `HEAD` names now, which is how it checks a document before advising about
it rather than describing the copy in its briefing. Nothing outside those commands
arrives on its own — an item something else created or closed reaches the
conversation when the Lead Product Manager asks, by surveying or by acting on it, and
not before — and edits under `docs/product` do not reach it that way at all, since
the tracker does not hold them. That is what `/refresh` is for, and what the
harness's own refresh does once enough has landed; between the two, `/refresh`
is how you bring an edit in before the threshold would.

`--new` is a different tool rather than the answer to staleness. A refreshed
conversation and a new one end up equally current; they differ in what they
remember, and that difference is the point. Start a new one when the history
itself is the problem — an unrelated topic where its memory of the last one is
not worth carrying — and refresh when the ground has moved under a discussion
worth keeping. `--new` replaces the recorded conversation: there is one for
each agent, so the previous discussion is not kept alongside it.

**A new conversation takes over what the old one had not finished.** What was
said, the provider session and the old picture are left behind, except that the
next recurring turn still opens with the last recurring turn's reply. Everything
still owed by the role or to it is taken over, whether you started the new
conversation or [a run of recurring passes did](../reading-what-the-recurring-tasks-found.md):

- every document written and not landed, with everything it was written with,
  sent, decided or settled as it would have been, and nobody writes it again;
- the runs that returned each document and what each one said, so the count
  that stops its publication goes on from where it was;
- documents handed back to the role;
- proposals nobody has decided, questions nobody has answered, and messages
  that were never answered;
- blocks sent as tool calls and not settled, and results the role had not yet
  been told.

Each keeps the name it had, and new ones are given names nothing already holds,
so a decision or a publishing result addressed to the old conversation still
reaches the document it was about. The role is told what it took over, by title,
on its first turn. You are told in two lines as the conversation opens, and told
nothing where there was nothing to take over. Where the old record cannot be
read, no new conversation is started and the record is left as it is, with the
reason.