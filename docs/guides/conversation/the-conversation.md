---
id: the-conversation
kind: guide
title: The conversation
covers:
    - internal/chat
    - internal/cli
    - internal/research
    - internal/beads
checked_at: 21a9c9e319a65339259703e4d5f6c47d7d1fcf5b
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
    at: 2026-12-08T15:16:38.459021Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5665, for document-5665.1 under the automatic approval policy
---

# The conversation

Part of: overview > conversations

For an operator who talks to the Lead Product Manager in `yoyo chat`. It answers
what that role reads, what it may change in the tracker and how, and how to
bring it an idea. The rest of the conversation guide is in the files beside this
one, listed under [the rest of this guide](#the-rest-of-this-guide).

The Lead Product Manager reads the product specifications — every Markdown file under
`product.specifications`, which defaults to `docs/product` — plus the open Beads
items, and discusses product intent with you. It owns the queue that serves that
intent, and it manages it directly rather than dictating changes for you to
type.

```sh
yoyo chat
yoyo chat --message "What is missing from the brief?" --json
```

That queue is a backlog with an order, and the order is the Lead Product Manager's.
What is admitted to it and what comes before what are product decisions — the
same intent it already owns, expressed as what to do next — while decomposition,
dependencies, and assignment stay a development manager's, which takes work from
the top of that order rather than choosing for itself. A role that disagrees
with the ordering proposes a change to it exactly as it would propose a change
to a goal; none of them reorders it or admits work to it. The order is written
down as Beads priority — 0 first, 4 last — so there is one place it lives rather
than a second copy that could disagree with the tracker. Within one priority, the
Lead Product Manager can put an item first with `place`, which records on the
item who placed it, when, and why: placed items are taken before the rest of
their priority, the one placed earliest first, and every listing of the queue
says so beside the item. At most three items are placed in one priority at a
time, `unplace` takes a placement back, and a placement ends by itself when the
item closes or its priority changes. A placement never lifts an item above a
higher priority, never starts one that is parked or otherwise held, and never
goes ahead of work on a change a run has already written. A placement orders
developer runs, so it cannot reach a step a role owes on an item, such as the
development manager taking off a design hold: for that the Lead Product Manager
uses `put-first`, naming the item and the role (`development-manager` or
`architect`). That role's next recurring pass is told the item above everything
else it carries and is handed it first, whatever its priority. The request ends
when a pass of that role takes the item or the item closes, `drop-first` takes it
back, and while a pass leaves it `yoyo status` shows it as NOT TAKEN with the
role's reason. While epic mode is on, work of an epic that moved up to her
because two passes of the role that carried it left it as it was can go back to
that role with `send-back`, naming the item and her reason: that role is woken for
it again with its count of passes started over, and the item is noted
([which epics the factory works on](../epic-mode/which-epics-the-factory-works-on.md#which-epics-the-factory-works-on) has the rules, and `yoyo epic send-back` is yours).
Whether a piece made in an epic is in it or out of it, she decides with
`epic-piece`, as the development manager does for the pieces that are her own
([what joins a named epic](../choosing-what-the-factory-works-on.md#what-joins-a-named-epic)).
When the architect or the development manager finishes an item carried in her
own conversation, she records it with `finished` and her reason, since only the
Lead Product Manager closes work: the item is noted, waits under a heading of
its own in the Lead Product Manager's next sweep, and is listed apart from the
role's own work until she closes it, or sends it back with `send-back` and her
reason, which the role's next pass is told
([the design](../../designs/finished-conversation-work.md)).
An item you raised on
purpose stays where you put it: the Lead Product Manager records it with
`operator_raised`, quoting your own words from a message you sent, and the
harness puts the `raised-by-operator` label on it with a note saying what you
said, when, and what it stood ahead of. While it carries that label no
reordering moves other work ahead of it, the item's own included, until you say
the raising is over and she records that the same way. `yoyo status` and
the dashboard list every item you raised, with your words, how many items it
stands ahead of now, and how long since your last word on it. Items at the same
priority that nobody placed are in no order anybody decided: the harness takes
them oldest-admitted first, so an item already waiting is not passed over for one
admitted after it while it can start — one that is held, unready, or waiting for
a slot that prefers another label still is — and the Lead Product Manager says
which comes first by giving it a higher priority or placing it. Admitting work says where it goes as part
of admitting it, because a new item has no identifier until the tracker answers
and an ordering left for a later step is an item sitting at the tracker's
default in the meantime — including for an item you approved from a proposal,
which is admitted at that default until the Lead Product Manager places it.
`/backlog` shows it to you in order, with what is holding each unready item back
and what would be pulled next.

The harness also pulls from that order on its own, and the difference is worth
stating plainly: `/work` is you naming an item, while `yoyo work` reads the same
order, takes what the tracker calls ready, and starts as much of it at once as
your configured capacity leaves free. `/hold` is what stops it choosing while
what is already running finishes, and every run it chooses records why that item
was the one — so work that started without you asking still says what it was
doing there. [Letting the harness choose the
work](../work/choosing-the-work.md) is the whole of it.

Work leaves the backlog in one of two ways, and both are recorded on the item.
`close` says the work is done. `retire` says it will not be done, and is the
only way admitted work leaves the queue without being done: there is no delete
and no third way, so scope you asked for cannot quietly disappear from the
queue — it is withdrawn in the open, with a reason, and the item afterwards says
it was retired rather than finished. Work you still want and do not want started
does neither: it is **parked**, which stops it being selected without taking it
out of the backlog, and is described in
[keeping the backlog true](proposals-and-the-backlog.md#backlog-state-that-has-stopped-being-true).

The context also says outright what those specifications record of the two
documents intent is written in — the brief saying what the product is and who it
is for, and the goals that serve it — naming each with roughly how much prose it
carries, and calling one that carries almost none a placeholder. That is what
makes the first conversation on a fresh repository the intended opening move
rather than a confusing silence: with no brief and no goals to read, the Lead Product
Manager says so, offers to draft both from your answers, and starts asking what
only you can answer — what this is, who it is for, what finished looks like. It
asks them one at a time. The opening reply says there are three, says which order
they come in and why that order, and then asks the first, because a paragraph
holding three questions gets one answer and loses the other two. It is a question,
and nothing waits on your answer. Nothing is blocked, nothing is written, later means later, and a
repository whose goals are already written gets no such prompt. The asking is
persona guidance, so a project that wants a different opening
[replaces it](../configuration/agents.md#personas) like any other part of the
persona.

One more section sits below those, and it is a different kind of thing: **what
the product ships today**, which is the README, the six operator documents the
README split put beside it — this guide, every file of it in this folder,
[how work flows](../../work.md),
[what comes back to you](../reporting/README.md),
[the guides on documents](../documents/document-identity.md),
[operations and recovery](../../operations.md), and
[working on yoyo itself](../developing-yoyo/running-the-checks.md) — the configuration guide, and
the help every command prints. It is labeled as exactly that — a description of
the implementation as built, never authority about what the product is for — so
that the role deciding what to build next can say which surfaces already exist
without you having to tell it. Where that description and a specification
disagree, the Lead Product Manager reports the conflict rather than settling it.
The set is named one document at a time, so adding a document to the README's
index does not show it to the Lead Product Manager; the
[configuration guide](../configuration/artifacts.md#what-the-lead-product-manager-sees-besides-them-and-what-it-does-not)
says what the set holds and why.

It changes nothing itself. On Claude Code it has no tools: no filesystem, no
commands, no network. On Codex it can read the repository under Codex's
read-only sandbox, with network access and outside integrations turned off, and
can write nothing. What it has instead are [tools](program-managers.md#tools-and-the-program-managers-log-reads):
capabilities the harness performs on its behalf — the tracker below, [a read of
one repository path at a recorded commit](the-other-agents.md#reading-the-repository-at-a-recorded-commit),
and [research](#bringing-it-an-idea-rather-than-a-work-item) where you have
configured a source. The first is the work tracker,
through a fixed set of named operations the harness carries
out for it — read an item in full, survey the open queue (a page at a time, or
narrowed to the items whose title or description contains given words —
open, in progress, blocked, or closed in the last 30 days — which is how it checks for an existing item before
admitting one; a parked item is marked "parked" beside its priority, with why
on the line under it, as in the listing the conversation opens with), create, attribute to a
goal, record [the agreed passages it serves](../configuration/goals.md#the-agreed-passages-an-item-serves) and [the documents it builds](../configuration/goals.md#the-documents-an-item-builds), update, label and unlabel, reparent, reprioritize, park and unpark, place
an item first among its priority and take that back, link and unlink a dependency, repair state the records have made stale, close, and
retire. Three further operations are about none of that: `handle` records
what became of a report another role filed, which is how the pile it is shown
[stops being asked about](../reporting/what-agents-report.md#who-reads-them-and-what-became-of-each-one),
`withdraw` takes back a proposal of the Lead Product Manager's own that you
have not decided yet ([below](proposals-and-the-backlog.md#proposals-and-deciding-them)), and
`directive` ends a directive you recorded, by resolving it into what now carries
it or withdrawing one that directs nothing
([below](steering-the-work.md#directives-and-the-work-they-pause)). Every
argument is validated before anything runs, at most ten actions happen per reply,
each one is recorded in the conversation's log as asked-for and then as applied
or failed, and all of them are printed to you as they happen. An action that
failed is reported as failed rather than described as done, and a block the
harness cannot read changes nothing itself, while the rest of the reply is
carried out ([below](#one-bad-block-loses-only-itself)). Some actions are more than one write,
and one that failed after part of it landed — or that failed without anything
being able to say whether it landed — is reported as neither: it says it did not
finish, and lists what landed and what nothing can say either way. Only "failed"
means the action changed nothing, so an action reported as unfinished is never
one to simply ask for again — see
[deciding what becomes of stopped work](deciding-stopped-work.md#deciding-what-becomes-of-stopped-work),
where the spend an action makes before it writes is the case this exists for. The distinction being drawn is
deliberate: arbitrary execution is what was refused, and a typed call against the
tracker is not that.

A reprioritize records the old and new priority, the role, conversation and turn
that changed it, and the reason given, appended to the item's notes in the same
write as the priority. If the live item cannot be read, the priority is left
alone: the harness cannot record an old priority it did not establish.

**One tracker action the harness cannot accept is refused on its own.** A title
over 200 bytes, a missing reason, a field no action takes or a decision naming a
run but no item refuses that action and nothing else: the other actions in the
block are carried out in the order the role wrote them, and the results the role
is given back list the refused one in its place, saying which action it was,
that it was not carried out, and why, so the role can send it again corrected
within the rounds the message has left. A refused action does not fail the turn
or a recurring pass, and is recorded as refused, never as tried and failed
([the design](../../designs/one-wrong-tracker-action.md)).

**A tracker block the harness refuses whole is handed straight back, inside the
same message.** Only a block the harness cannot read is refused whole: one that
is not valid JSON, has something after the list or a field no block carries, is
over its size limit, or asks for no actions or more than ten. Nothing in it
happens. Everything else the reply asked for is carried out as if the block had
not been there. The refusal
is a result like any other, so it comes back to the role as a further round of
the message you sent, in the harness's own words and saying how many rounds of
tracker actions the message has left, and the role reissues the corrected block
before its reply ends. You are shown the refusal and then what the reissue did,
and nobody has to relay anything. A refused round counts against the message's
four rounds. What the rest of the reply came to — a memory recorded, a read, a
question answered — comes back in the same round, and the role is told that only
the tracker actions have to be asked for again.

**One thing a creation is refused for is being work already in the tracker.**
Before an item is created the harness compares it against every item the tracker
holds, closed work included, and looks for two things: work already admitted from
the report or the directive this creation cites, and a child already carved out
of the parent it names carrying the same scope. Either one refuses the creation
and names the item, its state, and why it matched, in the result the role reads
and the line printed to you.

A proposal is never refused for any of this. What happens there is that the
harness does not admit it on an approved goal's authority: it comes to you with
the item it looks like named on it, and whether the two are the same work is
yours to say.

### One bad block loses only itself

A reply can carry several blocks: tracker
actions, proposals, concerns, research, reads, a question to another role,
memories, a document, and the rest. A block the harness cannot read, or one
that fails a check made before anything is recorded — a proposal under a goal
nothing states, a done condition no run can meet, a parent the tracker does not
hold — is refused on its own. Nothing in that block happens, and everything
else in the reply is carried out exactly as it would have been. The refusal is
recorded in the conversation's log as `reply.block.refused`, with the kind of
block and the harness's reason, and you are shown it beside what the rest of
the reply did; `--json` carries it under `refused_blocks`. The role is told what
was refused and why at the start of its next turn, or in the same message where
that message is already handing it results, so it can send the block again
corrected. Where a recurring task's pass took the turn, the refusal is written
onto the pass's record beside what the pass decided, which is what
[`yoyo sweeps`](../reading-what-the-recurring-tasks-found.md#reading-what-the-recurring-tasks-found) reads.

## Bringing it an idea rather than a work item

Most of what you say to the Lead Product Manager is intent: build this, do that
first, stop doing the other. Some of it is not. "What if we did X", "is Y worth
it", "should we move to Z" is a question, and the answer to it is usually
neither yes nor no — it is what the evidence says, what the product is already
committed to, what is still unknown, and a recommendation you can disagree with.

It works through one of those rather than answering off the top of its head. It
asks what it genuinely needs to know first, one or two questions at a time. Where
evidence would change what it would recommend, it gathers some. Then it weighs
the idea against your brief and your goals, because whether an idea is good in
the abstract is not what you asked.

**Gathering evidence is a second harness capability, and it is off until you turn
it on.** The role still has no network. What it has is the same arrangement it
has with the tracker: it names a question and one of the sources you configured,
the harness runs that source, and it hands back what came out. A source is a
command you wrote — see
[research sources](../configuration/conversations-and-reach.md#research-sources) — so what the harness may
reach is exactly what you named and nothing else. Only the question leaves your
machine, redacted and bounded on the way out; a project that configured no source
has the capability off, and the Lead Product Manager is told so and says it could not
check rather than answering from memory as though it had.

**What it concludes is written down.** The recommendation is one of four — adopt,
reject, defer, or run a bounded experiment — and it is recorded with the
reasoning, how the idea sits against the brief and the goals, the sources it
cites, what the evidence states, what it inferred rather than read, what it is
still uncertain about, and what argues the other way. Those last four are
separate fields on purpose: a paragraph is where the difference between a fact
and a hunch goes to die. Where it could not get adequate evidence it says so and
the recommendation reflects that, rather than answering confidently anyway.

`yoyo evaluation list` and `yoyo evaluation show <id>` read them back, and the
record keeps what the harness actually retrieved — from which source, at what
moment — beside the sources the Lead Product Manager cited. The two are different
claims: one is what it says it read, the other is what was fetched.

The documents of the product's intent — the brief, the goals, the non-goals,
the operating rules — are the Lead Product Manager's documents. It has no way to
write a file, so it hands the harness the document instead. A change it records
as consistent with intent, naming the work item that directed it — a rewording,
or rules you already gave — is approved as its own and sent through a reviewed
run without asking you, whatever your approval settings say, and the document
records that approval as the Lead Product Manager's, naming that item. A new
goals document or brief, and a revision of either that adds or removes a goal,
are not among those however they are marked: they always change what the goals
admit, and the Lead Product Manager is told so. Nor is a revision of either
that you had not approved as it stood, because her approval would make goals
you never approved read as approved. One she marks consistent whose reason
names no work item, where that is all that keeps it from being hers, is handed
back to her in the same reply, saying its reason must open with the work item
that directed it, and is not put to you. Anything
else is yours to approve: you are shown what would be written and asked; your `y` records the Lead Product Manager's revision and your
approval in it and sends its exact content through the same isolated run,
checks, and independent review a document confirmed under an automatic policy
takes, merged the way every change in your project is. Nothing is left in your
checkout for you to commit, except in a project with no reviewer configured,
where the approved document is written into your checkout for you to commit. A
project that keeps its intent in a separate companion repository has the run cut
from that repository, and the document lands there. Whose
approval it carries and the owning role are recorded in the document; see [writing a document from a
conversation](../documents/writing-a-document.md). A change that
moves what the goals admit or refuse is still yours to decide, and it says so.

## The rest of this guide

- [Proposals, and keeping the backlog true](proposals-and-the-backlog.md)
- [Steering the work, and directives](steering-the-work.md)
- [Talking to the other agents](the-other-agents.md)
- [Program managers](program-managers.md)
- [The triage docket](the-triage-docket.md)
- [Deciding what becomes of stopped work](deciding-stopped-work.md)
- [The conversation from Slack and on a terminal](slack-and-the-terminal.md)
- [How fresh the conversation's picture is](how-fresh-the-picture-is.md)
