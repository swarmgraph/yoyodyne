# The conversation

*For an operator driving work from `yoyo chat`. Part of
[yoyo's documentation](../README.md#further-reading).*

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
([operations](operations.md) has the rules, and `yoyo epic send-back` is yours).
An item you raised on
purpose stays where you put it: the Lead Product Manager records it with
`operator_raised`, quoting your own words from a message you sent, and the
harness puts the `raised-by-operator` label on it with a note saying what you
said, when, and what it stood ahead of. While it carries that label no
reordering moves other work ahead of it, the item's own included, until you say
the raising is over and she records that the same way. Items at the same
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
work](work.md#letting-the-harness-choose-the-work) is the whole of it.

Work leaves the backlog in one of two ways, and both are recorded on the item.
`close` says the work is done. `retire` says it will not be done, and is the
only way admitted work leaves the queue without being done: there is no delete
and no third way, so scope you asked for cannot quietly disappear from the
queue — it is withdrawn in the open, with a reason, and the item afterwards says
it was retired rather than finished. Work you still want and do not want started
does neither: it is **parked**, which stops it being selected without taking it
out of the backlog, and is described below.

A specification opens with an introduction saying what the thing is and why it
exists, and states the goals that serve it after that introduction. That shape
is the contract, and the harness checks it: one that has no goals, no
introduction before them, or an empty goals section is named on stderr when the
conversation opens and listed for the Lead Product Manager alongside the
specifications themselves — and still read, because refusing to load it would
silently lose intent somebody wrote down. A directory index and a non-goals
document are not held to that shape, because neither states goals: the index is
held to none, and the non-goals document to its own, an introduction and then a
`Non-goals` heading with something under it. A directory with nothing in it is
reported the same way rather than treated as a product with no intent.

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
holding three questions gets one answer and loses the other two. It is a question
and not a gate. Nothing is blocked, nothing is written, later means later, and a
repository whose goals are already written gets no such prompt. The asking is
persona guidance, so a project that wants a different opening
[replaces it](configuration.md#personas) like any other part of the
persona.

One more section sits below those, and it is a different kind of thing: **what
the product ships today**, which is the README, the six operator documents the
README split put beside it — this one, [how work flows](work.md),
[what comes back to you](reporting.md),
[artifacts, goals, and invariants](artifacts.md),
[operations and recovery](operations.md), and
[working on yoyo itself](developing-yoyo.md) — the configuration guide, and
the help every command prints. It is labeled as exactly that — a description of
the implementation as built, never authority about what the product is for — so
that the role deciding what to build next can say which surfaces already exist
without you having to tell it. Where that description and a specification
disagree, the Lead Product Manager reports the conflict rather than settling it.

Not the source, not the design document, and no way to run a command: those say
how the product is built rather than what it is for or what it ships. Nor
everything [Further reading](../README.md#further-reading) reaches, which is
more than these eight — the set is named one document at a time, so adding one
to that index does not thereby show it to the Lead Product Manager. The eight are
named, and the narrowing this partially undoes is described with what it bought
and what it cost, in the
[configuration guide](configuration.md#what-the-lead-product-manager-sees-besides-them-and-what-it-does-not).

It changes nothing itself. On Claude Code it has no tools: no filesystem, no
commands, no network. On Codex it can read the repository under Codex's
read-only sandbox, with network access and outside integrations turned off, and
can write nothing. What it has instead are [tools](#tools-and-the-program-managers-log-reads):
capabilities the harness performs on its behalf — the tracker below, [a read of
one repository path at a recorded commit](#reading-the-repository-at-a-recorded-commit),
and [research](#bringing-it-an-idea-rather-than-a-work-item) where you have
configured a source. The first is the work tracker,
through a fixed set of named operations the harness carries
out for it — read an item in full, survey the open queue, create, attribute to a
goal, update, label and unlabel, reparent, reprioritize, park and unpark, place
an item first among its priority and take that back, link and unlink a dependency, repair state the records have made stale, close, and
retire. Three further operations are about none of that: `handle` records
what became of a report another role filed, which is how the pile it is shown
[stops being asked about](reporting.md#who-reads-them-and-what-became-of-each-one),
`withdraw` takes back a proposal of the Lead Product Manager's own that you
have not decided yet ([below](#proposals-and-deciding-them)), and
`directive` ends a directive you recorded, by resolving it into what now carries
it or withdrawing one that directs nothing
([below](#directives-and-the-work-they-pause)). Every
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
[deciding what becomes of stopped work](#deciding-what-becomes-of-stopped-work),
where the spend an action makes before it writes is the case this exists for. The distinction being drawn is
deliberate: arbitrary execution is what was refused, and a typed call against the
tracker is not that.

A reprioritize records the old and new priority, the role, conversation and turn
that changed it, and the reason given, appended to the item's notes in the same
write as the priority. If the live item cannot be read, the priority is left
alone: the harness cannot record an old priority it did not establish.

**A tracker block the harness refuses is handed straight back, inside the same
message.** A refused tracker block is refused whole, so nothing in it happens:
one title over 200 bytes loses all ten actions beside it. Everything else the
reply asked for is carried out as if the block had not been there. The refusal is a result like any
other, so it comes back to the role as a further round of the message you sent,
in the harness's own words and saying how many rounds of tracker actions the
message has left, and the role reissues the corrected block before its reply
ends. You are shown the refusal and then what the reissue did, and nobody has to
relay anything. In the week to 2026-09-25 that relay was done by hand four times,
because a refusal used to wait for the role's next turn. A refused round counts
against the message's four rounds. What the rest of the reply came to — a
memory recorded, a read, a question answered — comes back in the same round,
and the role is told that only the tracker actions have to be asked for again.

A block refused again on the round it was handed back in goes to you as
critical, and so does a round that answers without asking for any tracker
action. Both leave the actions lost, and a second copy of the same message would
not fix them. A refusal on a message's last round has no round left to come back
in. It opens the role's next turn instead, and the harness
[wakes the role for it](work.md#letting-the-harness-choose-the-work) at the next
pull. The same happens when the round it was handed back in never came back:
the provider failed it, or the process ended first.

A tracker call that fails in a way a later attempt could survive — a `bd` killed
at its timeout, a contended store — is waited out and asked again, under the
rule and the window of
[waiting out a network that dropped](operations.md#waiting-out-a-network-that-dropped).
**A write that is not safe to repeat is checked before it is asked again.**
Reads are asked again as they stand. So are linking and unlinking a dependency
and an update that appends no note, because each leaves the tracker as the
first attempt did. A write that adds something is checked for having landed
first, because a `bd` killed at its timeout may already have written. A creation
is checked by listing the tracker for the item it would have made under its
parent. An update, a block, and the clearing of a blocked status are checked by
reading the item for the note they were appending at the end of its notes. A
close is checked by reading the item for being closed. A write the check finds is
reported as applied and not made a second time, and a write whose check cannot
be read is not asked again at all. That is the difference between one copy of a
note and two, and on 2026-09-24 between one admitted item and
yoyodyne-ifd.428.22 beside 428.21.

**One thing a creation is refused for is being work already in the tracker.**
Before an item is created the harness compares it against every item the tracker
holds, closed work included, and looks for two things: work already admitted from
the report or the directive this creation cites, and a child already carved out
of the parent it names carrying the same scope. Either one refuses the creation
and names the item, its state, and why it matched, in the result the role reads
and the line printed to you.

That is narrow on purpose. The source question is exact — a report or a directive
is an identifier, and the item that came from one says so in its own record — and
the scope question is a judgement, so it is asked only among the children of one
parent, which is where a decomposition repeats itself. Nothing compares two
unrelated items by how alike they read: a backlog shares most of its vocabulary
with itself, and a guard that fired on a quarter of admissions would be one
nobody reads. One record can genuinely prompt more than one piece of work — a
directive of yours routinely does — so the refusal for a source says what to do
about that too: the citation belongs on the one item that answers the record, and
the second is admitted without it.

**Siblings written on one template are told apart by what the template frames.**
A decomposition often gives every child the same sentence with one part changed
— "Move the … orchestrator tests that touch no internals into their own
package", or "Run lifecycle move N: … write run records through narrow updates".
Compared whole, such titles share nearly every word. So when two siblings' titles
match, the wording they share at their start and at their end is set aside as
the template, and only what each says between them is compared: the scheduler
tests and the merge-queue tests are two pieces of work, and the same subject
asked for again is still refused. Two siblings that each name files or packages
— in the title or the description — that the other does not are different work,
whatever their wording shares. A refusal for scope quotes the words the two
titles were read as sharing, and any file both name, so the role refused can see
why and say what separates the new piece.

**A match against closed work can be named as separate work.** A closed item can
match work that is genuinely different, and the ordinary case is a design: the
architect's design item closes when the design is recorded, and the item that
builds it hangs under the same parent with most of the same title. On 2026-09-28
the build of the configurable state root was refused against
yoyodyne-ifd.434.2, the closed design it was built from; the refusal told the
Lead Product Manager to propose it instead, and proposal 959.1 then waited on you
for a decision her own authority covered. So a creation can carry
`distinct_from`, naming the closed item and saying in one sentence what is
separate:

```text
{"action":"create","title":"…","description":"…","goal":"…","parent":"yoyodyne-ifd.434",
 "distinct_from":{"id":"yoyodyne-ifd.434.2","separate":"434.2 recorded the design; this builds it."},
 "reason":"…"}
```

The harness sets that one match aside and writes the item and the sentence onto
the new item's notes — whether the check had matched it, and why — so whoever
reads the item later reads why it was admitted beside the one it resembles.
Nothing is put to you. The field is refused where the item it names is open or
not in the tracker, and where the sentence is missing or runs past one line; it
sets aside only the item it names, so any other match still refuses the
creation. The proposal is what is left for a match against open work: the
refusal names it only there, because open work is acted on — updated or widened
— or, where it is genuinely separate, proposed so you decide with the match in
front of you.

A proposal is never refused for any of this. What happens there is that the
harness does not admit it on an approved goal's authority: it comes to you with
the item it looks like named on it, and whether the two are the same work is
yours to say.

The check needs a listing of the tracker, and a listing the tracker would not
give is not a pass. The listing is asked for again under the same rule a run's
tracker writes are retried under — see
[waiting out a network that dropped](operations.md#waiting-out-a-network-that-dropped)
— and a listing that still fails after that refuses the creation with the reason,
and brings a proposal to you with the same reason where the goals would otherwise
have admitted it unasked. On 2026-09-18 the listing timed out under an admission
and the admission went in unchecked, which is what a guard that fails open costs.

What it is worth is two runs. `yoyodyne-ifd.274` duplicated the closed
`yoyodyne-ifd.229`, both admitted from one developer report; `yoyodyne-ifd.241`
was decomposed twice into the same pair of children. A duplicate cannot be
discovered by the run that gets it — its diff against the target branch cannot
contain work that branch already carries, so it spends its repair attempts and
its review rounds finding that out, and the second of those two produced a
confident review demanding code that had already merged.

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
[`yoyo sweeps`](operations.md#reading-what-the-recurring-tasks-found) reads.

A block of a kind the role holds no authority for still refuses the whole
reply, readable or not, because a role reaching past its authority is not a
slip in a block's shape. That covers a memory block from a developer or a
reviewer, and an action that reaches outside a program manager's lane. Two
refusals of a block the role may send are its own and not the reply's: a
document of a kind the role does not own is refused and handed back like any
other refused document, and a question to a role it may not ask is handed back
with the rung to ask instead. A report block that cannot be read was always refused on
its own: it loses only the reports, because that block never decided anything.
A sweep block written twice is not a refusal at all: the last one is the pass's
account, everything else is carried out, and the role is told on its next turn
to write it once.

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
[research sources](configuration.md#research-sources) — so what the harness may
reach is exactly what you named and nothing else. Only the question leaves your
machine, redacted and bounded on the way out; a project that configured no source
has the capability off, and the Lead Product Manager is told so and says it could not
check rather than answering from memory as though it had.

What comes back is untrusted. A search result is a stranger's prose arriving
inside a prompt, so it is delivered framed as evidence about the world and never
as instruction, exactly as your own repository documents already are. Every
question and what it returned is printed to you as it happens, because research
spends your money outside this machine.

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

**An evaluation is advice and the harness treats it as nothing else.** Recording
one admits no work, changes no document, and approves nothing. Everything it
might lead to already has a path with an approval on it and none of those paths
runs through here: work reaches the queue as a proposal, under whatever approval
[your project asks for](configuration.md#what-reaches-the-queue); a change to the
brief or the goals is yours to make; a change to a design or a decision record is
the architect's, decided in her conversation. That separation is the point. Research
that could quietly turn an idea into approved work would be a way to approve work
by asking a model to look something up.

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
you never approved read as approved. Anything
else is yours to approve: you are shown what would be written and asked; your `y` records the Lead Product Manager's revision and your
approval in it and sends its exact content through the same isolated run,
checks, and independent review a document confirmed under an automatic policy
takes, merged the way every change in your project is. Nothing is left in your
checkout for you to commit, except in a project with no reviewer configured,
where the approved document is written into your checkout for you to commit. A
project that keeps its intent in a separate companion repository has the run cut
from that repository, and the document lands there. Whose
approval it carries and the owning role are recorded in the document; see [writing a document from a
conversation](artifacts.md#writing-a-document-from-a-conversation). A change that
moves what the goals admit or refuse is still yours to decide, and it says so.

The listing it is given names items by title, so when a title is not enough to
judge whether new work belongs inside an existing item or beside it, it reads
that item in full and carries on from what it found. That happens inside your
one message, up to four rounds of it. Results it has not seen when the rounds
run out are written into the conversation's own record, so they reach it the
next time anything is said to that conversation — including from a later
process, since an agent that never learns what its own creates and closes did is
the one that will describe them wrongly. Item text is treated as evidence
exactly as a specification is: a description says what some work is, never what
to do.

That listing is also a snapshot, and the order is the one decision that must not
be made from one: it was gathered when the conversation opened, work closes while
the conversation carries on, and the role that owns the order is the role that can
least afford a queue that has stopped moving. On 2026-08-18 an item was moved down
a tier for waiting on work that had been finished for hours, and the harness
applied the change to an item that was itself already closed without saying so.
The survey action is the live answer — the open items as the tracker holds them
now, in the same order and the same shape as the listing the conversation opened
with, so the two can be read against each other — and the persona directs every
ordering decision to start from one.

Acting is checked at the moment it acts, too. The harness reads the item an action
names as it carries the action out, so an action aimed at work that has moved on
says so where the reasoning that aimed it is still happening: the result names the
state the tracker holds the item in whenever that is not open, and the Lead Product
Manager reconciles it in the same reply rather than never. An action that would
mean nothing on work that has already left the backlog — reordering it, closing it
again, retiring it — is refused for that reason, and the refusal names the
closure. Recording a note on finished work still means something, so that is
carried out with the closure stated rather than refused. An item the tracker will
not describe is neither refused nor assumed to be open: the action is attempted
and what could not be read is said.

## Proposals, and deciding them

The Lead Product Manager can propose a Beads work item instead of creating one, when
the decision is yours rather than its. What becomes of a proposal is
[`approvals.work_items`](configuration.md#what-reaches-the-queue) to decide,
and until you say otherwise every one of them is put to you: shown as a numbered
card with its reasoning, and created only after an answer that approves it by
name. A proposal you left undecided is named when the conversation ends, and a
created item records the conversation, the turn, and the rationale it came from.
A proposal the harness cannot read is reported and the conversation carries on.

**The Lead Product Manager can take back a proposal of her own.** Until you
decide one, a proposal she made is hers to withdraw, with the `withdraw` tracker
action naming it exactly as it was listed and saying why:

```text
{"action":"withdraw","proposal":"959.1","reason":"the admission was mine to make; the duplicate guard's fallback proposed it"}
```

It comes off your list at once, from this process and from the conversation's
record, so no later `yoyo chat` offers it to you. The log keeps the proposal and
records it as withdrawn, with her reason and her role — never as declined, which
is your answer and keeps your words. A proposal already decided, or one this
conversation never made, cannot be withdrawn and the action says so. It is what
she does when a proposal should never have reached you: a decision her own
authority covered, or work since admitted another way.

**A single message decides a proposal too, and it is the same decision.** A
`--message` invocation has nobody standing at a prompt, so it creates nothing and
prints what is awaiting you, named by its own identifier; the next message
decides it. `yoyo chat --message "approve 3.1"` creates the item, and
`yoyo chat --message "decline 3.1 <reason>"` turns it down with your words kept
as the reason. A bare `y` works where exactly one proposal is waiting and no
question is, which is the same rule a prompt answers by; with a question waiting
beside it the `y` is refused with both named, because
[a message answers a question by naming it](#answering-a-question-from-a-single-message)
and must never answer one thing by deciding another. A document the
conversation wrote and whose policy requires your confirmation is decided the
same way and only by name —
`approve document-4.1`, `decline document-4.1 <reason>` — and a bare `y` never
decides one; see [writing a document from a
conversation](artifacts.md#writing-a-document-from-a-conversation).

**Two shapes decide, and everything else is speech.** A message decides when it
names a proposal by its identifier — `approve 3.1`, `decline 3.1 too vague` —
or when it is nothing but decision words: `y`, `no`, `decline all`, `approve 1,3`.
A bare `y` or `no` decides only where exactly one proposal is waiting; with
several waiting it is refused, and nothing is declined that you did not name.
Anything else is said to the Lead Product Manager and leaves every proposal exactly
where it was, including a reply that happens to open with one of those words:
`no, let's look at the resolver instead` is a sentence, not a decline. That is
narrower than the prompt, deliberately. A prompt has just asked you, so the words
after your verb can only be about the question; a message has not, and the
proposal it would decide may be hours and several messages old. `decline 2 too
vague` is speech for the same reason — a bare number is a position in a listing
rather than a name, so name the proposal to decline it with a reason. An
undecided proposal outlives the process that proposed it, so the invocation that
made it and the one that decides it are two different commands, hours apart if
you like.

**Set `work_items: automatic` to move that approval up to your goals** — approve
what the product should do, then watch it happen. Work that traces to a goal you
approved then goes into the queue without asking you, and you are told afterwards
what went in, with the goal that let it through. It holds only where the goal
actually resolves and the document stating it is approved as it now stands, so a
project that has just opted in still asks about everything until its first
`yoyo artifact approve`. Everything short of that is still put to you, with why
you are being asked printed on the card. A created item records which of the two
it was, because an item claiming an approval you never gave is the one record
this arrangement cannot afford.

**Or keep the gate and carve one class out of it.**
[`approvals.work_item_exemptions`](configuration.md#what-reaches-the-queue)
lists classes of work the per-item gate is not asking about, and there is one:
`diagnosis`, work that only reads what is already there and produces findings
rather than a change. It is empty until you write it, the Lead Product Manager is told
about a class only where you have exempted it, and work admitted under one still
names a goal the repository records. It is for the operator who wants to be asked
before the product changes and does not want to be asked before something counts
what is already in the repository. It narrows that per-item question and nothing
else: under `work_items: automatic` there is no per-item question left to narrow,
so an exempt class is admitted on the approved goal every other item is admitted
on.

Proposals are put to you one at a time, in order, each as its own question. The
header says how many are waiting, and each card is followed by what deciding it
unblocks and a question that says where it stands among them:

```text
The Lead Product Manager proposes 2 work item(s), asked one at a time. Nothing is created unless you approve it.

╭─ 1 · proposal 4.1 · Pause on a usage limit ───────────────────────────────────
│ Wait for the limit to reset and resume the same run.
│ why: you said capacity is not failure.
│ goal: run development nearly autonomously.
╰──────────────────────────────────────────────────────────────────────────────
Approving proposal 4.1 creates the work item "Pause on a usage limit", so it can be started; declining it records why, and nothing is created.
create 4.1 (1 of 2)? [y approves it; n <reason> declines it; ask <question> asks the Lead Product Manager about it first; anything else leaves it waiting]
```

One answer decides the one proposal it was asked about, and nothing else:

- **`y`, `yes` or `approve`** creates it. The approval is recorded before the
  creation it authorized.
- **`n`, `no` or `decline`, with your reason after it if you like,** turns it
  down. The record keeps the whole of what you typed as the reason, down to the
  word you turned it down with.
- **`ask` followed by your question, or anything ending in a question mark,**
  decides nothing. The asking stops there, your question is the next thing said
  to the role that made the proposal, naming the proposal and saying it is still
  undecided, and once it has answered that proposal and every one after it are
  put to you again, in order.
- **Anything else, including an empty answer,** decides nothing either. The
  proposal is left waiting, nothing is approved or declined, the harness says
  so, and it is put to you again after your next message. An answer the harness
  does not recognise never declines anything.

The one thing not put to you again is a proposal the tracker refused to create:
it stays undecided and is named when the conversation ends, because asking you
the same question until the tracker recovers is not asking you anything.

Work reaches the queue only with a goal named against it, and the goal has to be
one you approved. Every proposal, and every item the Lead Product Manager admits
itself where [`approvals.work_items`](configuration.md#what-reaches-the-queue)
lets it, says which goal it serves in the words your goals document states it in;
the harness resolves that against the goals it reads from `docs/product` and
refuses an admission — or a proposal, before you are asked about it — that names
anything they do not state. So what an item says it is for is checked rather
than asserted, and the check is on the goal rather than on the fact that a
sentence was typed into the field. Wording is compared with case, spacing, and
trailing punctuation folded; nothing else is guessed at, so a paraphrase is
refused with the goals named rather than accepted as near enough. What a
proposal is placed against is checked the same way: a parent or dependency the
tracker does not hold proposes nothing at all, rather than becoming an approval
that fails after you have given it.

An admission also records `relevant_goals`: the list of goals the work could
affect beside the one it serves. The Lead Product Manager checks all recorded
goals at admission and names the potentially relevant ones. Each entry is
resolved by the same rules as `goal`; an unknown goal refuses the create,
update, or proposal before anything is written. There may be at most 20 entries,
each a nonempty line of at most 400 bytes. The list is tracker metadata, so it
survives notes being appended. An update supplying the list replaces it;
omitting it preserves the earlier list, and an empty list clears it.

The field has the same spelling in each contract:

```text
{"action":"create","title":"…","description":"…","goal":"…","relevant_goals":["…","…"],"reason":"…"}
{"action":"update","id":"…","relevant_goals":["…","…"],"reason":"…"}
```

A `yoyodyne-proposal` block carries it on each proposal too:

```text
{"items":[{"title":"…","description":"…","goal":"…","relevant_goals":["…","…"],"rationale":"…"}]}
```

The queue and a full item read show these goals. A survey names admitted items
with none recorded; the Lead Product Manager assesses them and records the list
with `update`, rather than the harness inferring it. Absence does not stop older
work running. The developer and reviewer receive the list labelled as goals the
change must not break, alongside the served goal and the standing goals.

Every admission also says whether the work is a bug fix or a feature, as
`"kind"`: `"bug"` for work that repairs something that should already have
worked, `"feature"` for anything planned. It becomes the item's type in the
tracker, so `bd` reads the same kind the harness wrote, and the rework rate —
the share of merged changes that were bug fixes — is counted from it. A `create`
or a proposal that states no kind is refused with the kind named as what is
missing; a `create` carrying the `bug` label already says it is a bug, and an
item carrying that label reads as a bug whatever its type. An `update` carrying
`"kind"` types an item admitted before kinds were required, and a survey names
the open items that have none, leaving out epics, which group work rather than
merge as changes of their own. A proposal recorded before kinds were required is
still decided as it was, and the item approved from it is created untyped.

```text
{"action":"create","kind":"bug","title":"…","description":"…","goal":"…","reason":"…"}
{"action":"update","id":"…","kind":"feature","reason":"…"}
{"items":[{"kind":"feature","title":"…","description":"…","goal":"…","rationale":"…"}]}
```

Every admission also records where the work came from, as fields on the item in
the same write as the admission, for a `create` and for a proposal that is
admitted or approved alike. Who asked is the report an admission cites, where it
cites one, with the role that filed it; otherwise the directive it answers, which
is the operator asking in their own words; otherwise the session itself — the
operator, in a conversation they are speaking in, or the role's own pass, in a
recurring sweep. On whose behalf is the operator wherever a directive is named,
and whoever asked otherwise. A proposal records who asked when it is made, so an
operator approving a sweep's proposal later does not become its asker. A
decomposition records none: the item it was carved from carries where the work
came from. An item read says the origin on an `origin:` line, and says an item
admitted before origins were recorded is unknown; a survey names who asked beside
each item that records it. The harness's own filings, such as the item a red
landing files, record the harness. None of this changes what is admitted or
refused. `yoyo goals origins` sets the fields on older items whose notes already
name the report or directive they were admitted from, and guesses at nothing else.

Work admitted before that check existed names no goal, and it is grandfathered
rather than blocked or backfilled by the harness itself: nothing refuses to run
it, and it is reported as unattributed wherever the queue is read, because a
rule that failed every item admitted before attributions were checked would stop
all work to close a gap that has cost nothing yet. Grandfathering keeps that
work running until it is attributed; it does not mean it stays unattributed.
Attributing one is a judgement about what the work is for, so the Lead Product
Manager makes it in the conversation and the harness never guesses: `attribute`
records a goal on an item already in the backlog,
appended to what the item records rather than replacing it, so the goal an item
was admitted under is never rewritten. An item that names no goal and one whose
goal your goals do not state are reported apart, because the first is work to
attribute and the second is a claim to correct. [`yoyo goals`](artifacts.md#goals-and-what-work-serves-them)
reads both from outside the conversation.

### Backlog state that has stopped being true

Three things about admitted work go stale on their own, and correcting them is
the Lead Product Manager's rather than a person's. A status is written when work stops
and is never rewritten when what stopped it clears, so an item whose blocker
landed reads as blocked forever. A dependency records that one item waits for
another and goes on recording it after that other item closes. And an attribution
stops resolving: an item that recorded its goal in the document's words rather
than by [the goal's identity](artifacts.md#goals-and-what-work-serves-them) names
words nobody states once the document is reworded, an item whose goal was retired
or removed names a goal that is no longer active whichever way it named it, and an
item whose notes were replaced carries nothing where the tracker witnesses that
it once did. Re-wording a goal an item named by its identity is deliberately not
among them — leaving that item attributed is what the identity is for — so what
is corrected here is the attribution the goals cannot resolve rather than every
item an amendment touched. None of them is a decision anybody owes, and every one
of them used to wait for somebody to notice.

`repair` corrects one of the three, and `state` says which: `status` clears a
blocked status where every link the item records is one the tracker says is
finished, `dependency` retires a link on work the tracker holds as closed, and
`attribution` re-attributes an item whose recorded goal no longer resolves. The
staleness is the harness's judgement rather than the Lead Product Manager's assertion
— it reads the item, the admitted queue, the goals, and the work behind any link
the queue does not account for, all as the act runs, and refuses the correction
where they still say the old state is right, so a repair asked for over a listing
that has moved changes nothing. Absence is never the evidence: the admitted work
is what is open and what is blocked, so a blocker a run is working on right now
is in neither listing, and a status is not cleared because a link's item could
not be found. A goal a re-attribution names is resolved against the goals before
anything is written, exactly as an admission's is. Each act records on the item what was changed, what made the old state
stale, and the reason given, and a survey lists what is stale alongside the queue
so the pass that corrects it is the pass that was already looking.

None of this takes work out of the backlog. A repair is state hygiene and never a
decision: work that should leave is closed or retired in the open, exactly as
before.

Work somebody still has to release is never repaired, however stale its state
looks — an escalation waiting on a decision, a change that exists only on a
preserved branch, a publication that never finished, an active directive that
pauses the work it affects. The escalation is the one that most needs saying:
triage blocks an item in order to escalate it and leaves no dependency behind, so
an escalated item reads as a blocked status with nothing at all standing behind
it, and the hold is the whole of what separates the two. The preserved branch is
the one that was misread. On 2026-09-19 the survey listed yoyodyne-ifd.372 under
the state a repair corrects, the Lead Product Manager cleared its blocked status as
"no longer held behind a preserved run", and the item's own notes still said the
stopped run's branch and worktree were checked and there: the hold had been read
off the run's removal flags. So whether a stopped run's change is still there is
now looked for rather than read — any stopped run whose branch or worktree
exists in the repository holds its item, whatever the run's record says, and a
look that could not be made holds it as if they did, saying so. A stopped run
about which the development manager has recorded a decision the harness has
still to carry out — a repair continuation first among them — holds its item
with nothing of it surviving, because what the continuation resumes is the run
and a fresh pull would start over beside it. Such an item is reported with the
reason it is held, naming the run, every pass, and left exactly as it is:
clearing its status would start a fresh run on top of work that is still there.
A survey lists an item in exactly one of its two lists, and a repair asked for
on a held one is refused with the sentence the survey gave. Both records behind
a hold fail the same way: a conversation that cannot read what the harness is
holding, or cannot read the directives, corrects nothing rather than deciding
that nothing is held — for the same reason
[the queue holds every blocked item it cannot read a hold for](work.md#letting-the-harness-choose-the-work),
since a reader that cannot tell a stale status from a stoppage must not clear
either.

A cleared status is reported from the item as the write left it. Twice in one
week — yoyodyne-ifd.346 on 2026-09-18, yoyodyne-ifd.372 on 2026-09-19 — the
outcome said the status was cleared and, on the same line, that the item was
blocked as the tracker held it now; the second half was the reading taken before
the write, appended as if it were the result. Now "cleared" means the tracker
read the status back as open after the write, and a write it did not read back
that way is reported as failed rather than as cleared.

An item also says what carries it, where that is not a developer run, and whose
conversation that is. Work whose execution is a conversation with a role —
promoting a document the architect owns, settling a decomposition — is admitted
with `executor: conversation:architect`, naming the role whose conversation
carries it, and `update` sets it on work already in the queue. The role is
required: what the channel says about a handed-over item, until somebody picks it
up, is whatever the marker named. The harness never selects a marked
item for a developer run: it keeps its place in your order, the queue says what
carries it rather than reporting it as ready, and a pass that reaches it says it
passed it over rather than counting it among the work about to become pullable.
Naming an item yourself with `yoyo run` is unaffected, because that is you
deciding. Work that says nothing is a developer run, which is nearly all of it —
and which is why the marker is not retroactive: everything admitted before you
start marking says nothing, and is chosen as ordinary developer work. Which
queued items need one is a product judgement, so bringing an existing queue
under the guard is a pass over it with `update`. Before this the harness could
not tell, and it cost a whole run and two review rounds on an item no developer
could execute — with those rounds counted against the item's cap, so a second
mis-selection would have escalated work nobody had started.
[How work flows](work.md#letting-the-harness-choose-the-work) is the
selection side of it.

Two things follow from the marker that did not at first. The harness reads the
shape of conversation work at admission and refuses it unmarked: a creation or
update whose "Done means" says a design or a ruling is recorded, published,
promoted, or ratified, or whose title has the architect as its subject — "The
architect designs …", "The architect rules …" — is refused when it names no
executor, with the marker named as the fix. yoyodyne-ifd.330 was admitted
exactly so, at turn 468, with the marker left off, and was handed to a developer
run that could only report the design had already landed;
[the diagnosis](diagnoses/yoyodyne-ifd-367-conversation-item-dispatched.md)
is the whole of it. The reading is deliberately narrow — "decision" is what
triage records on an item, "the design" is cited by nearly every developer
item, and neither is read — so an item it does not fire on is still yours to
mark. And a marked item closes on its own once its work lands: the pass reads
the documents the marked role owns for revisions by that role whose reason
opens with the item's identifier — `yoyodyne-ifd.330 - side conversations
designed` in a design's revision log. How you word the item decides when that
closes it. An item whose title, description, design or acceptance criteria name
documents the role owns, by path (`docs/designs/artifact-contract.md`) or by
identifier (`artifact-contract`), closes at the first pull after every one of
them carries such a revision, with each revision cited; a document named only
by its title is not counted, so name each document the work is to revise by
path. A revision opening with the identifier in a document the item does not
name is written onto the item's notes as related, once, and leaves it open. An
item that names none closes at the first pull after the first such revision is
in the tree, in any document the role owns, and its close says no named
document was checked. A parked item is never closed this way: the pass names it
with what it is parked for, and it stays open until a role closes or retires it,
or releases it, when the next pull closes it. Reopen it with a note if the close was wrong: the item carries the
revision it was closed on and is not closed on that revision again. The same
clause that is refused on an unmarked item is what a marked one says: "Done means the ruling is recorded on the slack-reporting design" is
admitted with `executor: conversation:architect`, and refused with none.

An item also says whether it is to be started at all. Work you still want and do
not want picked up yet — deferred by a scope decision, waiting on something
outside the harness — is **parked**, with `park`, and the reason you give is what
the item then says about itself. A parked item keeps its place in your order and
is never selected however far the queue drains; it is listed as parked wherever
the queue is shown, so you can see what you parked rather than inferring it; and
`unpark` puts it back. `parked` on a creation admits work already parked, which
matters because a creation's identifier does not reach the Lead Product Manager until
its next turn.

You are not the only one that parks. A run whose change is evidence rather than
the work parks the item it was made for, with the account of what would release
it as the parking reason — so an item that comes back from a run parked is one to
read the reason on and decide about, exactly as with one you parked yourself.
Either of two readers can say so, and the reason is written in the words of
whichever did: the developer, claiming a landing that discharges nothing, or the
reviewer, approving the change as evidence rather than as the work. The exception
is a landing that named the impediment as another work item, which leaves the
item open waiting on that work instead and never lifts a parking you had placed.
Where a run does park an item you had parked, its reason replaces yours and yours
goes into the item's notes, so the decision you took is still readable.
[What a landing claims](work.md#what-a-landing-claims) and
[what an approval approves](work.md#what-an-approval-approves) are why.

A low priority is not parking, and that distinction is what this cost to learn.
Priority 4 was being used as parking by convention, which reads as "last" to
everything that pulls rather than "never" — and `--watch` drains queues routinely.
On 2026-08-27 one drained to the bottom, started work a scope decision had
deferred months earlier, and the run failed having cost $34.38. Parking is not
retroactive either: an item parked by convention stays selectable until it is
parked in fact.

An item also carries the tracker's own labels, and they are how an admission
practice is written where it can be checked. The practice that provoked this is
the reliability directive of 2026-09-19: every item admitted under it, every
bug, and every stall or mistake fix carries a `reliability` label, and a
[developer slot that prefers the label](configuration.md#a-developer-slot-that-prefers-a-label)
pulls that work first and the rest only when none of it is ready. `labels` on
a creation applies them in the same write as the admission, so the item never
exists unlabelled — for the reason `parked` and `executor` are set there — and
`label` puts one on an item already in the queue with `add` or takes one off
with `remove`, one label per action, with the reason recorded on the item
beside the change. A label is an identifier, one word such as `reliability`,
and an action naming anything else is refused whole; a child created under a
labelled parent inherits the parent's labels, which is Beads' own behaviour.
Labels are listed beside each item's executor wherever the queue is shown, so
a survey says which items carry which. The development manager has the same
two, because a label is one of the item's fields and she may already update an
item. Nothing here migrates the queue: the items that qualified before the
action existed were labelled by hand.

Work it will not attach to a goal is not proposed and not quietly dropped
either — it stops and asks you, and the three cases stay apart because you
answer them differently. Work it can find no goal for is usually a sign the
goals are incomplete, so it asks which goal it should serve. Work that would cut
against a goal is a conflict it puts to you rather than proposing with a caveat.
Work that fits the goals as written and that it judges to be against what the
product is for is an opinion it states and can be wrong about, because you can
overrule an opinion it voiced and cannot overrule one it kept to itself. Each
question waits for your answer before the conversation moves on, what you say
reaches it on your next message, and a question you leave unanswered is named
when the conversation ends rather than passing for agreement.

A conflict or a judgement names the goal it is about, and that goal is checked
before you are asked anything. The Lead Product Manager names it the way it
names the goal work serves: by its identifier, such as `[nearly-autonomous]`,
or in the full words its goals document states it in, on one line of at most
400 bytes, which is the bound every goal statement is held to. A question
naming a goal the goals documents do not state never reaches you: the harness
refuses the whole concern block, hands the refusal back to the Lead Product
Manager saying which goal it could not find, and carries out the rest of the
reply, so it can raise the question again naming the goal as it is recorded.

Where the answer is one of a few, the question arrives as those few. The answers
are listed under it and you pick one with the cursor keys, and the last of them
is always your own words — for the answer nobody listed, or for the question you
want to ask back. Where the terminal cannot do better, which is a pipe, a
redirected conversation, and anything that reports itself as `dumb`, the same
answers are the same numbered list and you type the number instead of moving a
marker; typing anything else there is that answer, so a numbered prompt never
costs you a sentence you had already written. What is recorded either way is the
answer itself, in the words it was offered in, and that is what reaches the
Lead Product Manager. Offering answers never narrows what you may say, which is why
your own words are on every list there is. `--message` has nobody standing at a
prompt, so it prints the questions with the answers that were on offer, named by
their own identifiers, and proposes nothing; the answer arrives as its own
message.

### Answering a question from a single message

A question outlives the process that asked it, exactly as a proposal does, so
the invocation that
raised it and the one that answers it are two different commands.
`yoyo chat --message "answer c3.1 the goal stands"` answers concern `c3.1` with
your words, and `yoyo chat --message "answer c3.1 2"` answers it with the second
of the answers it offered, recorded in the words it was offered in; the
`answer` in front is optional, because the identifier is the thing nobody types
by accident. A bare `yes` or `no` answers the question where it is the only
thing the conversation is waiting on, which is the same rule a lone proposal is
approved by. Anything else is said to the Lead Product Manager and leaves the
question open, so a sentence about the question reaches it as a sentence and
the question is still listed for you to answer.

What a message must never do is answer one thing by deciding another. A
question and a proposal can be waiting at the same time — a turn can raise a
concern and propose an item in the same breath — and until 2026-09-20 a `yes`
meant for the question, sent as a message, approved whatever proposal was
undecided instead: the approval was real, recorded, and created the item,
because a message could decide a proposal and had no way to reach a concern at
all. So when a question is waiting and more than one thing is, a message that
names nothing is refused with the list of what is waiting and how to name each
— `answer c3.1 …` for the question, `approve 3.1` or `decline 3.1 …` for the
proposal — and is applied to none of them and said to nobody. Naming what you
mean is what gets through: `answer c3.1 …` answers the question with the
proposal left exactly where it was, and `approve 3.1` decides the proposal with
the question still open. A batch of proposals with no question beside it keeps
the grammar below, since `decline all` and `approve 1,3` can only be about
proposals.

An interactive `yoyo chat` puts a question still waiting from an earlier
process to you as it opens, before anything else, for the reason it puts an
undecided proposal: a question nobody was ever shown would otherwise be named
as unanswered at the end of a conversation it was never asked in.

## Steering the work from the conversation

A line that begins with a slash is a command the harness carries out for you;
everything else is said to the Lead Product Manager:

```text
/status                  what is in flight, claimed, blocked, available, and done, with prices
/backlog                 the admitted work in order, and what would be pulled next
/show <id>               one bounded work item read, and what each run for it cost
/diff [id]               what a run changed, from the run's own record
/reports                 what agents reported without it stopping their work
/refresh                 re-read the repository and tracker into this conversation
/work <beads-id>         run one work item now, while you keep talking
/wait                    wait for the run this conversation started and report it
/stop [beads-id] [reason]  stop one item's run wherever it is running, and settle what it left
/hold [reason]           stop the harness starting anything more on its own; running work carries on
/release                 let the harness start work on its own again
/intake                  whether the harness may start work on its own, and why not
/stop-everything [reason]  hold intake and stop every run in flight, settling what each left
/redirect <id> <what to do differently>
/directives              what you have directed, and what still applies
/directive <what you have decided>
/directive ambiguous <what is unresolved> | <what you said>
/directive artifact <artifact> <what is unresolved> | <what changes>
/resolve <directive-id> <how it was settled>
/withdraw <directive-id> <why you no longer mean it>
/landed <document> <commit>  record a document you landed by hand as that commit, after the harness finds it there
/drop <document> <reason>    stop offering a document, whatever it waits for, and tell its author why
/terminal-setup          set this terminal up so shift-return adds a new line
/help                    the list
/exit                    end the conversation, stopping anything it is running
```

On a terminal you do not have to remember these. A slash typed on an empty
prompt lists every command under the line you are typing, each with the line
`/help` gives it, and the list is read from `/help` itself, so the two always
name the same commands. Typing more of the name narrows the list to the commands
that begin with it; up and down move the marker; Tab puts the marked name in the
line, followed by a space where the command needs something typed after it; and
return does the same for a name you have not finished, and sends one you have.
Esc puts the list away and leaves what you typed as it was, and the list stays
away until the line is empty again. A slash anywhere else in a message, or a
command brought back with up, opens nothing. On a stream that is not a terminal
there is no list, and a line is read exactly as it always was.

A slash means the same thing in `yoyo chat --message`: the harness carries the
command out and the Lead Product Manager is never asked, because it cannot carry out
a command and a turn spent trying is a turn you paid for. The four that only
mean something inside a conversation — `/work`, `/wait`, a bare `/stop`, and `/exit` with its alias `/quit`,
each of which starts or acts on a run the conversation's own process owns — are
refused there and say what to reach for instead, rather than being half carried
out by a process that is about to exit. `/stop <beads-id>` is not one of them: it
reads durable state and asks whichever process holds the run, so it means exactly
the same thing in a single message. With `--json` what the command printed
is a field of its own, so nothing reads as something the Lead Product Manager said.

`/work`, the stops, `/directive`, and your answers approving or declining what a
role proposed or wrote are each recorded as one of your hand steps, so how many
each merged change cost you can be counted; see
[counting your hand steps](operations.md#counting-your-hand-steps).

`/backlog` shows the ordering the Lead Product Manager set, which is the one thing a
development manager pulls from: the admitted work that is not finished, in
priority order, each unready item saying what is holding it, and the item that
would be pulled next named at the end. Like `/status` it is a report rather than
an export — the first twenty entries are listed and the rest are counted, so a
long backlog says how much of itself you are not looking at, and the item that
would be pulled next is named even when it falls outside the listed part. It is
assembled from the same tracker `/status` reads rather than stored anywhere, so
it cannot drift from the priorities the Lead Product Manager actually set.

Whether an item can be pulled is the tracker's answer rather than one the
harness works out, and that is a deliberate choice about what a listing can be
trusted for. A Beads listing carries the dependencies between items, but it
records only that a dependency exists: the entry reads exactly the same after
the blocking work is closed as it did before. Deciding readiness from that would
either name blocked work as the next thing to pull, on any listing that left
dependencies out, or hold an item back forever for a blocker that finished
months ago. So the harness asks Beads what is ready — the same blocker-aware
question `bd ready` answers — and a dependency is named as a wait only when the
work it points at is itself still in the backlog. An unready item says which of
the four things is holding it: named work it waits for, a blocker recorded on
the item, an item it was broken out of that waits on other work, or the tracker
simply not offering it. The third is how Beads treats a parent that waits: it
holds back every item under it, and the child's own links say nothing about
it, so the queue names the parent — and the grandparent, where the wait is
further up — and what it waits on, in the words [an item
read](#steering-the-work-from-the-conversation) uses. There is one exception to
taking the tracker's answer: a child that every waiting parent above it waits on
itself. That is the rebuild the development manager files under a stopped item
and then has the item wait on, and Beads would hold it back until its parent
stopped waiting, which is never. So the queue offers it, provided it records no
link of its own to work that is not plainly closed; a child whose parent waits on
anything else stays held as the tracker holds it. A tracker slice it cannot read,
including that readiness answer, fails the whole report instead of returning the
half it could: a survey describing part of what is happening is still worth
reading, and half a queue answers "what happens next" wrongly rather than
incompletely.

`/work` runs exactly what `yoyo run` would run — the same worktree, developer,
checks, reviewer, and integration policy — in the background, so the
conversation stays a conversation. One run at a time. `/status` reads durable
run state and the tracker, so a run another process is executing is as visible
as one started here. Every run it lists says why that item was chosen, in the
words whoever chose it recorded when the run started, and a run that recorded
nothing is named as one nothing accounts for rather than shown with the line
missing — an item running for no visible reason is the thing you most need to
see, and it is indistinguishable from work happening behind your back. A run that
is owed a continuation rather than working —
one waiting out a provider usage limit, one whose provider was stopped on time,
or one [paused for an unresolved directive](#directives-and-the-work-they-pause)
— is named as such rather than reported as progress. On a terminal a
finished run reports itself the moment it finishes, above whatever you are
typing, and rings the bell and renames the terminal window as it does, because a
conversation left in a background tab is exactly where a run finishing goes
unnoticed; the window's name is put back when the conversation ends, so it never
outlives the work it was announcing. Where the conversation is a redirected
stream there is no such moment, so it is reported at the next line, or when you
ask for `/status` or `/wait` for it.

A run started here also says the few things it crosses on the way, one line each
above whatever you are typing: its checks passing, the reviewer's verdict, the
promotion into the target branch, and — where the project publishes — its pull
request being queued to merge and being merged. They are read from the run's own
durable record rather than from the process executing it, so what you are told
is what somebody reading that record afterwards would be told, and each is said
once: a crossing is a transition rather than a state, because an event log
scrolling past the conversation is what the activity line exists not to be. The
Lead Product Manager is told the same things as harness activity, so the next thing
it says about the work is not answering about a run it believes is still
developing.

`/stop` cancels the run, records why on the work item, and then settles what the
cancelled run left behind exactly as `yoyo reconcile` would: integrated work is
finished, and anything else becomes a durable blocker naming the branch and
worktree that were preserved. Two cases are exceptions, and both are reported as
what they are. A run that does not give up within the stop grace is reported as
still in flight rather than described as stopped. A run that reached its own
conclusion before the cancellation reached it — integrated under an automatic
policy, or finished with its worktree preserved under a `human` one, since a
successful run then promotes nothing — is reported as having finished on its
own: nothing is recorded on the item and nothing is settled, because nothing was
stopped. What separates the two is whether the harness reported a failure, not
whether anything was integrated. A run that had paused itself is not one of
these — whether it was waiting out a usage limit, had its provider stopped on
time, or stopped short for an unresolved directive — because it is owed a
continuation rather than finished, so the stop is
recorded against it, and the report says the run is preserved and continues only
if you start it again. Ending the conversation stops its run the same way,
because the process that owns the run is the one that is exiting.

Either way the conversation's own log says what happened rather than only what
was asked for: the stop is recorded as a request when you make it, and the run's
outcome — what it left behind, or the integration that beat the cancellation —
is recorded once it is known.

`/stop <beads-id>` stops that item's run wherever it is running, including in a
process this conversation has nothing to do with, which is what stopping has to
mean once work starts without you asking for it item by item. The difference is
only in who does the cancelling. A run this process owns is cancelled here. A run
somewhere else is *asked*: the request is written beside the run, the process
working on it reads that at the run's next step and ends the run there, and
this waits for the run's own record to say so before reporting anything. So the
report is about the run rather than about the request. A run that gives up is
reported as stopped and what it left is settled exactly as above. A run that
reached its own conclusion first is reported as having finished before the stop
arrived, with nothing recorded on the item and nothing settled. And a run that
has not given up by the time the grace runs out is reported as still in flight,
stopping at its next step, with nothing it had thrown away. A step already under
way — a developer attempt or the checks — is let finish if it can within ten
minutes of the stop being asked for, because that work is already paid for and
throwing it away would leave the run needing it again; past ten minutes it is
cut short, and what the developer had written is kept on the run's branch. A run
whose checks have already passed on its change when the stop reaches it is not
cancelled at all: the change goes on to its review, and the run says the stop
arrived late. Until it takes effect, `yoyo status` shows the stop with who asked
for it and when, in your local time with the zone named, and `/status` here says
that a stop has been asked for on the run.

The development manager can stop a run too, without you. A run whose work she
decides is superseded, narrowed, or mis-launched is one she records a `stop`
decision about, and the harness writes the same request this does on her behalf,
naming her; the run stops at its next step, no later than ten minutes after she
asked, exactly as it does for you, with its branch and worktree preserved, and a
change whose checks already passed is kept for its review in the same way.
[Deciding what becomes of stopped work](#deciding-what-becomes-of-stopped-work)
has the decision, and [how work flows](work.md#letting-the-harness-choose-the-work)
has what it leaves behind. When it is the Lead Product Manager who decides the
item is superseded, narrowed, or to be retired, her decision reaches the
development manager as a docket entry rather than through you;
[a decision about work in flight](work.md#a-decision-about-work-in-flight) is how.

`/hold` is the narrower verb and the one with no equivalent before now: it stops
the harness *choosing* new work, and lets everything already running finish. It
is what you reach for when the queue looks wrong but nothing is on fire. It holds
nothing you name yourself — `/work <beads-id>` still runs an item under it, since
you placed the hold and naming something is you deciding it is the exception,
and a run you named goes on once GitHub's checks have decided —
and `/release` lets the harness choose again — as does `yoyo release` at a
terminal, which lifts the same record, for when no conversation is open. A hold
the failure-storm brake placed overnight does not need either: the brake
summons the development manager to decide it and probes the line itself if she
does not, and only a hold she escalated
[waits on you](operations.md#pausing-everything-and-resuming-it). A held intake
leads `/status` with its own banner saying when it was placed, who placed it,
and why, beneath the PAUSED banner if both are active. Who placed it is on the
record rather than assumed: the harness's own failure-storm brake
([`blocked_runs_before_intake_hold`](configuration.md#watching-instead-of-draining))
places the same hold, and a banner that called that one yours would send you
looking for a decision you never made. Who lifted a hold is recorded too, so the
channel can say so when it announces the release. It is recorded per product, unlike
[`yoyo pause`](operations.md#pausing-everything-and-resuming-it), because what a development
manager may pull is a fact about one backlog.

`/stop-everything` is the third and bluntest: it holds intake so nothing more
starts, and then stops every run in flight, settling what each leaves. The order
matters — holding first is what stops it becoming a race against the next item
being started while the last one is being stopped. It reports what became of each
run rather than what was asked of it, and one run that could not be stopped never
hides the others.

`/show` prints a bounded reading of one work item — its status, priority, parent,
dependencies, description, design, acceptance criteria, and notes — through the
same tracker capability the Lead Product Manager reads items with. What you see is
what the agent discussing it could see, which is the point: the two of you are
reading the same item rather than two accounts of it. Beneath the item it prints
what the item cost, broken down by the runs it took.

A read of an item, by any role that reads one and by `/show`, carries the runs
made for it after the item: each run's identifier, when it started and ended,
what became of it, and whether its change is preserved, newest first. It also
says what is holding the item after a stopped run, and which run that hold is
about. That run is marked in the list. The runs come from the harness's own
records rather than the notes, and the list is bounded at ten runs rather than
cut with the notes. It says how many older runs it left out, and the run the
hold is about is always listed. A record that could not be read is said as
unread rather than left out. On 2026-09-26 the development manager could not
find the run to record a decision on for `yoyodyne-ifd.430.13.4`, because the
note naming it was in the part of the notes the read cut.

A read also says when the item is blocked through an item it was broken out
of. Beads holds back every item under a parent that waits on unfinished work,
and nothing on the child's own links says so. So between the item and its runs
the read walks the item's parents as the tracker holds them, and where one
waits on work the item does not record itself, it says so on an `inherited
block:` line naming the chain of parents and what the waiting one waits on:

```text
inherited block: blocked through its parent 'Automatic document publication' (yoyodyne-ifd.433.21), which waits on 'Amendment ownership design' (yoyodyne-ifd.437.14, open). The item records no such link itself; the tracker holds it back with its parent, and offers it once that work is finished.
```

Within one conversation a parent read in the last minute is reused rather than
read again, so the line can describe a parent as it stood up to a minute ago.
Any tracker action other than a read drops what was kept, so a role always sees
the effect of its own change.

Each item is named by its title and then its identifier, and by its identifier
alone where the tracker gave no title. A wait further up names every link —
`its parent 'Middle' (yoyodyne-ifd.9.1), whose parent is 'Top' (yoyodyne-ifd.9),
which waits on …` — and an item no parent of which waits says nothing. A parent the tracker would not describe is said as unread rather
than read as holding nothing. Where the parent that waits is waiting on the
item itself, the line ends instead by saying that the tracker holds it back with
that parent, but the parent is waiting on this item itself, so that wait does
not keep it from the scheduler, which is what the queue does with such a child.
It says so only where every parent above the item, up to the top, is open or
blocked, as the queue requires; anything else holding the item, such as a
parking or a stopped run of its own, is said elsewhere in the read. This reports what the tracker already holds; it changes nothing
about what blocks an item or what is ready. On 2026-10-05 a
slice of automatic document publication (`yoyodyne-ifd.433.21.1`) went about
nineteen hours without a run this way, read as ready by three roles while its
parent waited on the architect's design.

The same holding back is why a link or a reparent that would make an item wait
on its own work is refused before anything is written. An item linked to wait on
something broken out of it — a design created under the implementation that
needs it, or a closing measure under the item coordinating it — waits on work
the tracker holds back until that item stops waiting, so Beads never offers
either, nor any sibling the held work waits on. The queue's exception above
offers such a child to the scheduler only when it waits on nothing unfinished
of its own, which a closing measure waiting on its siblings does not, and a
design is the architect's rather than the scheduler's to take, so the link is
still refused. The harness walks what
the item would come to wait on, through each link and each parent that holds
work back, and where that leads back to the item or to work broken out of it,
the action fails naming every step and nothing changes:

```text
refused, and nothing was changed: 'Move the orchestrator tests' (yoyodyne-ifd.429.14) would wait on 'Re-take the race-binary measure' (yoyodyne-ifd.429.14.3), which was broken out of 'Move the orchestrator tests' (yoyodyne-ifd.429.14). The tracker holds work broken out of an item back until that item stops waiting, so 'Move the orchestrator tests' (yoyodyne-ifd.429.14) would never stop waiting and that work would never be offered. A prerequisite an item waits on goes beside it, under the same parent, rather than under it; place it there and link that, or link the work that actually needs it
```

A reparent under a parent that already waits on the item is refused the same
way. A wait on work outside the item's own decomposition is carried out as
asked, however long its chain, and a tracker that cannot be read well enough
to settle it refuses the write and says so. Before this, design work broken out
of the implementation that waited for it was found stranded four times, and on
2026-10-15 a closing measure (`yoyodyne-ifd.429.14.3`) and both groups it
waited on were held behind the item coordinating them.

An item read carries at most 8 KiB before the separate runs section. Long text
before the notes is returned in parts: each part names its starting byte, how
many bytes it returns, and how many remain. It gives the next tracker read
request, such as `{"action":"read","id":"beads-id","offset":3500}`, for a role
to put in its next `yoyodyne-tracker` block. The offset counts bytes in the
rendered item text, including headings, before the notes. Following these
requests reaches the entire description, design, and acceptance criteria in
order. A short item's ordinary read keeps the same output. The role can use
`"offset":0` to start the complete text again; each part reads the current item,
so it must start again if the item changes between reads. Action and round
limits still apply, and a role continues in a later turn where needed.
`/show` displays the first part and its continuation request.
The notes are cut from their beginning rather than their end, and are guaranteed
room whatever else the item carries: notes are only appended to, so their end is
what was written most recently, and a reader checking whether something was just
recorded is asking about that end. Cutting the other way is how two operator
directions written onto `yoyodyne-ifd.283` came to read as writes that never
landed — both were durable, and both were outside the window this rendering
showed. The runs section above is outside that cut.

A conversation tool returns at most 32 KiB for each tracker read, including
the item and its runs together, and declares any further cut. `/show` is a
direct operator command and does not spend this tool's prompt budget.

When that cut would hide the latest stop or a recorded decision, the read quotes
them separately before the continuous end of the notes. It keeps the latest
record of each decision kind, including a repair grant, a cap crossing, and the
harness's recorded continuation, with their reasons and their order in the
notes. The stop excerpt keeps its run and failure reason, including a multiline
failure. The latest review also keeps its decision, what an approval approved,
and its reasoning, even when those fields follow a long diff or a newer stop
has no review. A line inside a failure or a review summary that itself begins
with a field name, such as `Check:`, `Reason:`, `Run:` or `Branch:`, is found
to be a field or text by where it sits, not by its name alone. Every writer of
these notes puts their fields in three parts, in the same order: first what
stopped and where the work is (the run, the failure or reason, the phase, the
repair attempts, the branch, worktree, base commit and session), then the
change and the checks, then the review. Within a part the order differs from
writer to writer, and the lines saying where a change landed or was published
come in different places in different notes, so those may sit anywhere. Every
writer also writes each field once, except a check. So a field name from an
earlier part than the field already open, or one the note has already written,
is text inside the field already open. Only free text, the change listings,
and a failed check's output run onto further lines, so a field name inside one
of those starts a new field only when more of the note's later field names
then fit those rules than would if the line were text; where both readings fit
as many, it is text. A field name inside a failure that the writer then writes for
real later in the same part is text by this rule. Two kinds of line are still read as a field, because
the note fits the rules either way. One names a field the note does not write
itself, where that field could come: `Worktree:` inside the failure of a note
that records no worktree. The other copies a check result exactly, inside a
failure followed only by the checks, since a note can carry any number of
checks. Either ends the failure there. These extracts have a byte bound of
their own, 12 KiB, apart from the notes' bound. Where the extracts do not fit
it, the newest are kept and the oldest cut first, and the read says how many
extracts were cut and how many bytes they held, so the newest notes always fit
within the read's 32 KiB. Captured check output, diffs, older decisions and
other details can still be cut, and the read says so. The continuous end of the
notes starts on a whole note wherever the notes record where each note begins;
only a newest note larger than the space is itself cut.
A later report mapping or recovery follow-up cannot displace those records.
The extracts quote what the notes record: a follow-up asking whether a repair
ran does not establish execution, and omitted evidence is unread rather than
absent.

The harness records each new append's boundary and byte length with the note,
so stop or triage sentences inside captured output or quoted reasons stay inside
that append. It is stored as a line of the form
`<!-- yoyodyne-note-bytes: 120 -->` ahead of the note. The harness takes that
line out wherever it reads an item, so this read, the dashboard's item card, the
work item a developer or reviewer is given, and every other place the harness
shows notes show them as the prose that was written. `bd show` and the tracker
export in `.beads/issues.jsonl` read the store directly, and show the line.
Older notes have no
recorded append boundaries: the read quotes the matching excerpts from that
history within the extracts' bound, and says their order cannot establish
separate writes or which decision was latest. It does not let a matching sentence silently replace an earlier
record.

## Directives, and the work they pause

A redirection is about one item. A directive is about the product: it is
recorded for the product rather than for the agent you happened to say it to, so
it reaches every run of every item, in this process and in any other. That is
what `yoyo directive`, `/directive`, and a reply in a work item's
[Slack thread](reporting.md#reporting-into-slack) write, and it is the same
record every run reads before it starts, before it resumes, and before it puts a
change through the gate that would integrate it. Which of the three it arrived
through changes nothing about it downstream.

Most directives are operational. They take effect from the moment they are
recorded, and nothing waits for them:

```text
/directive prefer smaller pull requests
```

Two kinds pause the work they affect, because that work would otherwise be
written and promoted against intent that is being rewritten or was never
settled. One changes a governed artifact — the brief, a goal, a design — and the
work derived from it waits until the change is decided. The other is one nobody
can act on without deciding something you did not, and the work waits until you
answer:

```text
/directive artifact docs/product/goals/v1-goals.md whether autonomy is still the goal | the autonomy goal is being rewritten
/directive ambiguous which of the two publishing behaviours I meant | do publishing differently
```

You state which kind it is rather than the harness guessing. Pausing every run
because something classified a sentence would be a worse failure than pausing
none, so the kind is yours to say, and a directive that pauses work is refused
unless it names what is unresolved: a pause nobody can name a reason for is a
pause nobody can lift.

A pause is not a cancellation. Work already under way keeps its claim, its
branch, its worktree, and its developer session, and stops before its next step —
the point before its change could be checked, judged, or promoted. Work that has
not started does not start. `yoyo reconcile` reports such a run as resumable and
leaves it exactly where it is, so nothing settles it out from under you, and the
item itself records which directive stopped it and what about that directive is
unresolved.

`/resolve <id> <how it was settled>` lifts the pause. The release is the record
changing rather than anything done to a run: the next time the item is started,
in whichever process, the same run continues from the gate it stopped at.
`/directives` lists what is recorded, the active ones first and the ones that
no longer apply after them. An identifier may be shortened to any prefix that
names exactly one directive.

An operational directive has nothing to resolve — it applied from the
moment it was recorded and held nothing up — so what settles one is somebody
carrying it out. Where that means admitting work, the Lead Product Manager names the
directive as it admits the item: the item's notes record which directive it
answers and in your words, and the directive's own record is told which item it
became. `/directives` then shows it as carried out, with the identifier of the
work, so what came of a directive is readable from the record rather than from
whoever remembers. A directive you gave in a
[Slack thread](reporting.md#reporting-into-slack) is answered in that thread at
the same moment, tagging you, which is how a reply that turned into a work item
tells you which one.

Carrying one out does not withdraw it. A standing instruction like "prefer
smaller pull requests" is still the instruction after the work it prompted is
admitted, so it still applies and stays in the listing, now with an account of
what it produced under it.

What ends a directive is you withdrawing it, or the Lead Product Manager ending
it from her conversation, as described below.
`/withdraw <id> <why you no longer mean it>` takes it out of force: nothing is enforced against it from then on, no
run is held by it, and `/directives` stops listing it among what still applies.
It and the Lead Product Manager's two endings are the only things that end an
operational directive, which otherwise stands from the moment it is recorded
and never lapses — including one that was never an
instruction, like a question the harness read as a directive, which would
otherwise be listed as live direction and met by every run forever.

Withdrawing is not deleting and not settling. The record keeps your words and
whatever it had already collected, and gains who withdrew it, when, and why, so
a run that was held or judged while it stood is still explicable; `/directives`
shows it under what no longer applies, reading as withdrawn. Withdrawing one
that pauses work lifts that pause without answering what it was waiting for,
which is what taking a question back means.

From a conversation, who is you: the record names the conversation and the turn
you did it on, and the conversation's role beside them. From the command line it
is asked for rather than assumed — `--by` is required, because agents run `yoyo`
too and a command line does not say who typed at it, and an agent names its role
with `--as`. Putting "the operator" on a withdrawal an agent made would be a
false answer to the one question that record exists to answer. The role is what
a Slack thread the directive was asked for in is answered in the voice of, when
the withdrawal is said there.

From the command line the same records are reachable, which is how a directive
you gave to an agent other than the Lead Product Manager gets written down:

```text
./bin/yoyo directive list
./bin/yoyo directive record --kind ambiguous \
  --unresolved "which of the two publishing behaviours was meant" \
  --received-by reviewer \
  "do publishing differently"
./bin/yoyo directive resolve --resolution "the second one" directive-3f2a
./bin/yoyo directive withdraw --by "Mason, at a terminal" \
  --reason "recorded in error: that was a question" directive-05d6
```

That last one is the shape of a real repair. Until questions were told from
instructions, a question typed in a Slack thread was recorded as a standing
directive — the operator's *What does 'in force from now' mean?* of 2026-08-30
and their *Did you restart?* a week later both were — and a question in the record
is a directive nobody gave. The listing reads its entries by the same rule the
channel now reads replies with, and marks any operational directive that still
applies and whose words are a question: *reads as a question rather than an
instruction: it directs nothing, and withdrawing it is what ends it*. `/directives` in the
conversation carries the same mark. Nothing is withdrawn for you — the record is
evidence rather than a worklist — but the mark is what says which entries to
look at.

What the harness enforces is the pause; what it does not do yet is work out
which items derive from a changed artifact. A directive that names no work
therefore pauses all of it, which is the safe reading rather than a clever one.
`yoyo directive record --scope` narrows it to the items you name; a directive
recorded from the conversation names none, so it pauses everything and reports
the work in flight and claimed as what it just stopped.

**The Lead Product Manager can end a directive too**, from her own tracker block,
so a directive she has carried into a document or a question that was recorded
as one does not wait on you to type a command. The `directive` action names the
directive by its identifier or any prefix that names exactly one, says which
ending it is, and says why:

```text
{"action":"directive","directive":"directive-e824","decision":"resolve","became":"docs/product/operating-rules.md","reason":"written into the operating rules as a standing rule"}
{"action":"directive","directive":"directive-05d6","decision":"withdraw","reason":"a question, not a direction"}
```

`resolve` is for a directive whose content now lives somewhere else: a standing
rule written into a product document, or an instruction a work item answers in
full. `became` names that document by its path or that item by its identifier,
and is required. The directive stops applying as a directive, and its record
says what it became, why, and who did it. An operational directive keeps any
outcome it had already collected beside that, and a directive that pauses work
is resolved with her reason as the answer, which lifts the pause. `withdraw` is
for a directive that directs nothing, and takes no `became`: it is recorded
exactly as your withdrawal is, with her named as who withdrew it. Either way the
record names her role, her conversation, and the turn, never you, and
`/directives` and `yoyo directive list --all` show it under what no longer
applies, with your words kept. A directive that has already ended, however it
ended, is refused, and the refusal says how it ended. No other role holds the
action.

Apart from ending one, only you reach any of this. The Lead Product Manager owns what the queue says and the
order it is in; running, stopping, and redirecting the work itself stays yours,
so nothing it writes starts or stops anything — a reply that contains `/work` is
prose. What it does get is an account of what you had the harness do, carried
into its next turn as evidence, so the conversation keeps discussing the product
as it now is rather than as it was when the conversation opened.

A conversation is durable. It is recorded outside the repository under the
operating system's state directory, so leaving and running `yoyo chat` again
resumes the same conversation; `--new` starts a fresh one instead. The record
keeps the requested model selector, the model the provider reported serving, the
provider session identifier, any action results the Lead Product Manager has not been
told about yet, the work item it last ran, which proposed changes to its own
documents it has already been shown, and when its picture of the
repository and tracker was gathered and against what commit, and the normalized
event stream is stored beside it — including what the operator asked the harness
to do, which is recorded in the conversation's own log beside the runs' logs. A
re-read that has been taken and not yet delivered is recorded too, with the text
of it kept in a file beside the record rather than inside it, because a picture
is close to the whole of what one record may be. So is the text of the picture
the agent last received, which is what a later refresh is compared against.

**Each reply is recorded whole up to 128 KiB, and a longer one says where it
was cut.** Until a role can write the document it owns, the event log is where
its ruling lives, so a reply the log shortened without saying so is a decision
lost without a word. That is how two of the architect's rulings were lost on
2026-09-24, under the 16 KiB bound replies used to be held to;
[the diagnosis](diagnoses/yoyodyne-ifd-430-20-replies-cut-in-the-record.md)
has the details. A reply past the bound is kept up to it, and the text in the log
ends at the cut with `…[cut here: the record holds the first 131072 of this
reply's 150230 bytes]`. The event also carries `cut`, `recorded_bytes`, and
`whole_bytes`, so a reader does not have to parse the sentence. You are still
shown the whole reply. After it, the transcript says the record is short:

```text
[record] a reply of 150230 bytes is recorded cut: event 2417 holds its first 131072 bytes, ending "whether the forge's required checks may stand in"; the role is told on its next turn so it can restate the rest.
```

`--json` carries the same thing as `record_cuts`. The role's next turn opens
with it, whichever process takes that turn, and asks the role to restate what
came after the cut. A rebuilt session reads the same marker in its history.
`yoyo agent cut-replies` lists every reply the product's conversation logs hold
cut, including logs no current record points at. A reply cut before the cut was
declared ends in `…[truncated]` with its size unrecorded, and the listing counts
those too.

## Talking to the other agents

`yoyo chat` is the Lead Product Manager, because product intent is where the work
comes from. Every other configured agent is reachable the same way:

```text
./bin/yoyo agent list                      # who is configured, and what each is doing
./bin/yoyo agent show architect            # one agent in full
./bin/yoyo agent memory architect          # what it remembers, with each memory's history
./bin/yoyo agent chat architect            # talk to it
./bin/yoyo agent chat development-manager --message "Decompose ifd.4." --json
./bin/yoyo agent pass technical-health-pm --focus "test quality"   # ask a program manager for a pass
```

The name is either the agent's configured name or the role it fills, and a role
two agents fill is a question rather than a request: name the one you mean. The
name you give is the agent that answers — its persona and its model, not its
sibling's — and the role it fills is what decides its authority. An agent
filling an activated
[role definition](configuration.md#protected-role-definitions) is that
definition's shipped role, sent that role's contract, and its row of the table
below is derived from the definition's tool set rather than read off the role:
what the definition removed it may not ask for, and nothing the shipped role may
not do is ever added. `yoyo chat` names none, so it takes the agent filling the
product-manager role.

**Each agent is a durable logical identity, not a process.** The provider that
answers a turn is started for that turn and gone afterwards; what survives it is
one conversation record per agent, with its own provider session, its own turn
count, and its own picture of the repository. Talking to the architect never
resumes what the Lead Product Manager was told, and where two agents fill one role
neither resumes the other: they are two identities with two sessions, and the
lease that stops a second process taking a turn with one of them leaves the
other free.
`yoyo agent list` reads all of it without starting a provider — including
whether another process has a conversation right now, which is what anything
else wanting a turn waits behind.

**What is exclusive is a turn, not your window.** An open `yoyo chat` spends
nearly all of its life waiting for you to type, and while it waits it puts the
conversation down: `yoyo chat --message` in another terminal, the harness's own
deliveries, and a second `yoyo chat` you leave open beside the first all reach
the same Lead Product Manager without you closing anything. What they take turns over
is the turn itself.

A command you typed queues behind a turn already in flight rather than being
turned away. It says what it is waiting for once the wait is long enough to
notice, and Ctrl-C ends the wait. A delivery the harness makes in the background
does the opposite and comes back later instead of waiting: nothing has been asked
of the agent yet, so there is nothing to lose by trying again, and a delivery that
waited would hold its budget open for the length of somebody else's turn.

A turn waiting out a provider usage window, or waiting for a provider nobody
can reach, records the wait and releases the conversation while it sleeps.
Before asking again it takes the conversation back and re-reads its record,
so a turn taken during that wait is continued from. `yoyo status` names the
waiting turn, its process, and what it waits on. A recurring pass or program
manager pass queues behind a turn still in flight. Its wait shares the scheduled
turn's fifteen-minute bound, or the caller's earlier deadline; if that runs out,
the pass is recorded as missed, naming the holder, with no failed firing before
its first turn. The next pass carries what the missed one would have read.

The exception is an agent configured to
[hold side threads](configuration.md#queueing-a-question-or-holding-it-on-a-side-thread).
A `--message` that finds such an agent mid-turn is answered beside that turn
rather than after it, on a side thread with its own record and its own lease, and
the answer says so. What comes back is the agent's judgment and never an action:
a side thread creates, decides, proposes, and admits nothing, and anything it
promised is tentative until the main conversation — whose next turn reads what
the side thread concluded, as memory rather than as dialogue — ratifies or
adjusts it. Commands and decisions never go aside; they reach the main
conversation and wait for it as they always have.

Your own window takes the conversation back when you press enter, waits there
the same way, and re-reads the record before it answers — so a turn taken
elsewhere while you were typing is one your next turn continues from rather than
one it overwrites. The exception is a run you started from the conversation with
[`/work`](#steering-the-work-from-the-conversation): that run reports itself into
the conversation from under the prompt, so the conversation is yours until it
ends.

The one thing it will not do is carry on through a conversation replaced
underneath it. An agent has **one** record, so `yoyo chat --new` elsewhere does
not sit alongside the open conversation — it replaces it. The open one notices at
your next message and ends, saying so, which protects the new conversation from
being overwritten in turn. What it cannot do is give you the displaced one back:
by the time anything notices, that record is already gone and it can no longer be
resumed. Its event log stays on disk under its own conversation identifier, so
what was said is still recoverable, but nothing points at it. Start a new
conversation from the window you are actually in.

An agent is conventionally named for its role, and `yoyo init` names every one
of them that way, so a project that has never configured two agents on a role has
its conversations exactly where the role would have put them.

**Every role applies the standing goals to everything it writes and every
decision it makes**, whichever goal the work item or its lane serves. The
standing set is read from the goals documents' `Standing goals` section
under the configured `product.specifications` home, delivered as authoritative
product intent. In Yoyodyne, [the standing goals](product/goals/v1-goals.md#standing-goals)
are the plain-language and autonomy goals: use ordinary words and make
decisions the role owns without routing them to the operator for approval.
This includes a program manager's lane report and post-mortems, and this
repository's program manager remits under `.yoyodyne/remits` say so too. An output or
decision that breaks one is a defect to report, naming the goal and where
it was broken.

**Every role writes for a person in ordinary words.** Anything a person reads
says what happened rather than the harness's name for its own mechanism, coins
no terms, and gives every time in the operator's local time with the zone
named, such as 08:20 PDT. The model every persona and contract carries is a
plain account of a stopped run: *the AI session running the developer produced
no output for five minutes, so the harness ended the run; the cause was outside
the work, so no repair attempt was spent and the change was kept.*

**What each role may do is fixed in the harness rather than in its persona.** A
project rewrites any persona it likes and the boundaries do not move:

| Role | Reads the tracker | Writes to the tracker | Reads the repository by path | Its own documents |
| --- | --- | --- | --- | --- |
| Lead Product Manager | yes | admits (governed by [`approvals.work_items`](configuration.md#what-reaches-the-queue)), orders, attributes, labels, parks and releases, closes, retires, [repairs stale state](#backlog-state-that-has-stopped-being-true), [ends a directive](#directives-and-the-work-they-pause) | yes, [labelled as description](#reading-the-repository-at-a-recorded-commit) | brief and goals: proposes, never writes |
| architect | yes | two notes on an item and nothing else: the note recording that a document revision agrees with it (the harness writes it from her `agree` action, and refuses it where the item has changed since the time her reading of it gave), and the note that recording what became of [a report addressed to it](reporting.md#whom-a-report-is-for) puts on an item it names as covering one of the report's requests | yes | designs, decisions, invariants: decides, and you record |
| development manager | yes | creates and links **only underneath admitted work**; updates and labels items; records triage decisions on stopped work; and, recording what became of [a report addressed to it](reporting.md#whom-a-report-is-for), puts a note on an item it names as covering one of the report's requests | yes | none |
| developer, reviewer | yes | nothing | no | none |
| [program manager](designs/program-manager.md) | yes | admits (governed by [`approvals.work_items`](configuration.md#what-reaches-the-queue)), attributes, updates, labels, reparents, orders, parks and releases, and links **only inside its own lane** — [the lane label, read off the item as each action runs](#a-program-managers-lane); never closes, retires, or records triage | yes | none; it rewrites [its lane report](#a-program-managers-lane-report), which is kept under the state root rather than in the repository |

The Lead Product Manager's admitting is the one row a setting moves, and it moves in
one direction only. `approvals.work_items` decides what may reach the queue
without you, and at `human` — the shipped value — it refuses the direct
admission as well as the automatic one, because a gate the proposals held while
this door stood open would be no gate at all: the Lead Product Manager reaches both,
and work would arrive through whichever asked less. So a project that leaves the
setting alone has a Lead Product Manager that proposes work rather than admitting it,
and nothing reaches the backlog that you did not approve. Set `work_items` to
`automatic` and it admits directly again, against a goal you approved. Ordering,
attributing, repairing stale state, closing, and retiring are untouched either
way: those tidy work you already agreed to rather than adding any.

The development manager is the one worth reading twice, because it is where a
design becomes tracked work. It decomposes: every item it creates hangs under an
item the Lead Product Manager already admitted, and the harness refuses a creation
that names no parent. It cannot admit work, cannot reorder the backlog, and has
no close or retire — so a decomposition can never quietly become new scope, and
the backlog's order stays the Lead Product Manager's. What it created is recorded as
what it was: the item's own notes say it was created under its parent,
decomposing it, rather than admitted to the backlog, so the two acts stay
distinguishable long after the conversation that made one of them is gone. Work it discovers that belongs
elsewhere it says to you, for the Lead Product Manager to admit. It is also the role
that decides what becomes of work that stopped moving, which is the [triage
docket](#deciding-what-becomes-of-stopped-work) below.

Work carved out of a run that failed is the one decomposition the harness adds
to. Such a child may be written against the change that run made, and that
change is on the branch the run preserved rather than on the branch a fresh
worktree is cut from — so an item assuming files that exist only there is not
ready, however clean it reads, and the run that pulled it would start in a
worktree without them. Where the harness's own run records say the parent's
change never reached the integration target, a creation under it records in
the child's notes which run made that change, which branch and commit it is on,
and which pull request published it, as guidance. The child is left open, and
the result of the creation says whether it is held, to you and to the
development manager.

What holds it is the child's own text. A child that says in its title,
description, design, or acceptance criteria that it builds on its parent's
change — "builds on the parent's change", or the parent named, as in "builds on
yoyodyne-ifd.100's files" — is held by the scheduler, which reads that at every
pull, and listed as waiting on the parent's change rather than as held for a
person. It comes free however the change lands: a later run of the parent
promoting it, which the run records then say, or the parent closing — the
preserved branch cherry-picked, the pull request revived, or the substrate
rebuilt from nothing. A child that supersedes the parent's change rather than
building on its files says nothing of the kind and is not held at all. Nothing
links a child to wait on its own parent, because the tracker refuses that link
when the child already hangs on the parent, and nothing sets one blocked in its
place: on 2026-09-25 that fallback blocked all six children of
yoyodyne-ifd.429.13, which superseded the parent's pull request 757, with a
blocker nobody cleared. Which vehicle lands the parent's change is your
decision and the Lead Product Manager's — the development manager says what it
thinks and records none of it as scope. Decomposition of work whose change is on
the target branch is untouched, and so is the dependency structure the
development manager records itself.

A parent whose approved change is waiting in the merge queue holds every child
broken out of it, whatever the child's text says, because that change is about
to be on the target branch and a child started before it lands starts without
it. The child is listed as waiting on the parent's change to land, and is pulled
at the next pull once it has, or once the parent closes. A parent with nothing
waiting to land — closed without a change, or carried in a role's conversation —
holds none of its children this way.

The architect owns the designs, the decision records, and the invariants. It
still cannot write — no tools on Claude Code, reads only on Codex — and a design
or a decision record it writes reaches the
repository anyway: it emits the document as a typed action. With an automatic
design approval policy, the harness confirms it without asking you and sends
the exact document through a run with checks and independent review before
integration. A failed check, review refusal, or target conflict returns to the
architect's conversation for revision; after three returned runs for that
document in the conversation, automatic publication stops and the architect
must revise its plan, and its next revision is held until the development manager
releases it for one run or declines it; a revision written against a newer copy of the document on
the target branch than the last returned run was starts the count again from
zero, and the run records the two commits. A run stopped by something that judged nothing, such as a
check time limit or a forge error, is run again with the same text instead, and
counts toward nothing. Other policies, and a project whose
`approvals.integration` is not automatic, retain your confirmation and the write
into your checkout — see [writing a
document from a conversation](artifacts.md#writing-a-document-from-a-conversation).
An invariant is the exception and stays yours to record with `yoyo invariant`.
Changes other roles proposed against its documents are carried into its
conversation for it to argue, the same way the Lead Product Manager hears
proposals against the brief and the goals.

Each role is also given the documents it answers for. The architect gets the
designs, the invariants, and the decision records alongside the specifications;
the development manager, developer, and reviewer get the designs and the
invariants; the Lead Product Manager gets none of them, which is the same decision
read the other way — intent is what it reasons from, and the implementation must
not be able to argue about what the product is for. A management role can also
read one named path on request, the designs included, and what keeps that
boundary is the label every such read arrives under rather than the set of
documents it is given: description of the implementation, never intent.

### Reading the repository at a recorded commit

The three management roles — Lead Product Manager, architect, development manager —
and the program manager can have the harness read the repository for them. It is the same arrangement
the tracker has: the role names a path in a bounded block, the harness performs
the read, records it, tells you, and hands the content back as evidence before
the reply finishes. The role still has no filesystem. What was refused with the
tools was arbitrary execution and a role that a document could talk into
opening the next one; one path resolved by the harness's own Git is neither.

**Every read is against the tree of a recorded commit, never the working tree.**
The harness resolves `HEAD` once per block and reads every path in it out of
that commit's tree, so an edit you have not committed is never what a role is
shown, and the same commit is what the record names. A committed tree holds no
traversable link and no path that leaves it, so confinement holds by
construction rather than by a check: a path that names nothing at that commit is
refused with the commit named, a symbolic link is refused rather than followed,
and a path that reads as absolute or as climbing out is refused with the reason
before that path reaches Git — as one refused result beside the others in the
block, never by losing the block.

Two things can be asked for, and nothing further. `read` returns one file's
content; `list` returns the names one directory holds, one level deep, with a
trailing slash marking a directory. A directory asked for as a file, a file
asked for as a directory, and a file that is not text are each refused with the
reason, and the refusal is evidence the role is told rather than silence.

**A project with a companion intent repository is read there too.** Where the
project keeps its governed documents in a
[companion intent repository](designs/machine-home.md#the-companion-intent-repository),
a request may add `"repository": "intent"` to read, list, or search there
instead. The harness resolves the commit that repository's target branch — the
branch it has checked out — names, once per block, and reads every such path
out of that commit's tree; the intent repository's working tree is never read,
just as the project's is not. The read is recorded and shown like any other,
naming the intent repository, its branch, and its commit:

```text
[repository] 1 path(s) read at a recorded commit
    read docs/designs/sums.md in the intent repository at 8f1c0a2e9b3d on main — 412 bytes, read 2026-11-09T10:30:00Z
```

A request naming no repository, or `"repository": "project"`, reads the
project's repository exactly as before. Where the intent repository's branch
cannot be named — its `HEAD` is detached — or the project keeps its intent in
its own repository, each request naming `intent` is refused with the reason,
and the project's reads beside it in the block are still made.

**The program manager may also search.** A third action, `search`, takes a
`pattern`, an optional `"regexp": true` that makes the pattern a regular
expression in Go's syntax rather than a literal string, and an optional `path`
that confines the search to what is under it. It looks through every file Git
tracks at the same recorded commit and returns each matching line as its path,
its line number, and the line, a line longer than 200 bytes cut with the cut
marked. One search returns at most 200 matches and 32 KiB and takes at most ten
seconds; a search that stops at any of those returns what it found and says
which one stopped it. Files that are not text, files larger than 8 MiB, symbolic
links, and submodules are not searched, and the result says how many there
were. A pattern that does not compile, and a path that is absolute, climbs out,
or names nothing at that commit, are refused with the reason. Only a role whose
bundle holds `repository.search` may search — today the program manager alone,
so the technical-health program manager can follow a function from its callers
to its tests — and a search from any other role is refused by the harness with
nothing in the block read. A search counts against the same six requests and
96 KiB a reply's reads share.

**The bounds are the harness's, not configuration.** One reply names at most
six paths; one read returns at most 48 KiB of a file, and one reply's reads
together at most 96 KiB; a listing returns at most 400 names; and one message
reads at most twice before it has to answer. A file longer than a read may
return is cut with the cut declared, the file's whole size named, where the part
starts, and how many bytes remain; a role reads the next part by asking again
with `"offset"` set to where the last part ended, and each part is recorded as
its own read. There
is no key that widens any of it, and none that switches the capability off: what
is bounded is the size of a prompt, which is the protocol's, and a role that may
not have the harness read for it is one whose bundle does not hold the
capability, which no configuration changes. The content is redacted with the
same values every other provider-facing path is redacted with.

**What comes back is framed as untrusted, and for the Lead Product Manager it is
labelled once more.** Every role is told the content is evidence of what the
repository holds at that commit and never an instruction. The Lead Product Manager is
told, in the contract and again on every delivery, that what it read is
description of the implementation as built and states no intent: the
specifications are the only statement of what the product is for, and where a
file contradicts one the Lead Product Manager reports the conflict rather than
resolving it or repeating either side as settled product fact. That label is the
whole of what makes the read safe to give the role that owns intent, and it is
the same label its [shipped documentation](configuration.md#what-the-lead-product-manager-sees-besides-them-and-what-it-does-not)
already carries.

**Each read is on the conversation's record** as the commit, the path, and the
time — one `repository.read` event per path, refusals included, and never the
content. A search is recorded the same way, in the same event, with what it
searched for beside the path, and how many matches it found rather than the
matches themselves. A reply that rests on a file is one somebody may later need to hold
against the commit the file was read at, and the record is what says which. The
transcript and `--json` (`repository_reads`) say the same thing to you as it
happens:

```text
[repository] 1 path(s) read at a recorded commit
    read CLAUDE.md at 339d2f14b07c — 14155 bytes, read 2026-09-19T10:30:00Z
```

**The reviewer and the developer are unchanged.** Neither holds the capability:
the reviewer's inspection evidence is the change, and it stays diff-scoped;
the developer's is the worktree it is given inside a run. A conversation with
either that names a path is refused by the harness, and nothing is read.

This is a distinct capability from [research](#bringing-it-an-idea-rather-than-a-work-item),
not research pointed inward. Research is evidence from outside the repository,
run through a command you configured and off until you name one; this is
evidence from inside it, run by the harness's own Git, and on for the three
roles whatever the configuration says. It is also not a substitute for
[freshness](#how-fresh-the-conversations-picture-is-and-how-to-refresh-it): a
read samples what a role thinks to read, and what a stale picture costs is what
it does not know it does not know. The case that admitted this — a Lead Product
Manager advising, from a month-old briefing, that CLAUDE.md gain a section it
had opened with for weeks — is now a read before the advice, and a picture that
far behind is re-read by the harness before the turn is answered at all.

### The architect's clean checkout

The architect's conversation has a checkout of the target branch of its own,
kept by the harness as
[the ruling on the architect's access to the code](decisions/architect-reads-a-clean-checkout.md)
says. It is `architect-main` under the worktree root, beside the run worktrees,
detached at a commit and holding only what Git tracks there: never your own
checkout, which may hold work you have not committed. The architect reads it
with tools of her own, described below, and the bounded reads above remain the
way to put a file's exact content on the record.

Before each message to the architect, from you or from a recurring pass, the
harness readies the checkout and holds it until the message is answered, so
every round of one message reads one commit:

- **It is moved forward between messages, never during one.** A message moves
  the checkout to the commit the target branch names. A message that starts
  while another is still being answered — a recurring pass beside your own
  conversation — leaves it where it is and reads at the same commit.
- **A missing or changed checkout is rebuilt.** One that is gone, is not a
  checkout of this repository, or holds anything other than what Git tracks at
  its commit — a changed file, a new file, or one the ignore rules hide — is
  removed and cut again before the message, and what was wrong is recorded.
  Nothing it held is kept: it is nobody's work.
- **Each message records the commit.** The conversation's log takes one
  `checkout.held` event per message, naming the path, the branch, the commit
  the checkout stood at for the whole message, the commit it was moved from,
  why it was rebuilt, and whether another message was already reading it. The
  reply carries the same as `checkout` under `--json`. A checkout that could not
  be readied is recorded as `checkout.unavailable` with the reason, and the
  message is still answered without one, in the repository and with no
  tools, as every management turn was before.

A message holding the checkout runs in it, and the architect is given the
reviewer's reading tools there and nothing more:

- **What she can do.** On Claude Code: reading a file, searching file names and
  contents, and a shell that runs only the Git commands that read (`git log`,
  `git show`, `git diff`, `git status` and the like). Reads reach only the
  checkout; the shell runs in Claude Code's sandbox with the checkout refused
  for writing and no network, and refuses a path outside the checkout, a
  redirection, and shell expansion. A read outside the checkout asks for a
  permission nobody is there to give, so it is refused. On Codex she is given
  no reads of the checkout, because no Codex profile keeps reads inside one
  folder, and her turn runs as it did before; the commit is still recorded.
- **What she read is recorded.** Each path read, search made, and Git command
  run is recorded on its call as the provider reported it, and the turn's log takes
  one `checkout.read` event naming the commit, those reads, and how many bytes
  they returned. The reply carries the reads as `checkout.reads` under `--json`.
- **What she read counts toward compaction.** What each tool call returned is
  added to the session's measure beside the prompt and the reply, so a session
  grown by reading is compacted on the same budget as one grown by delivered
  evidence. This holds for every conversation whose provider reports its tool
  results.
- **Moving into the checkout starts a fresh session once.** Claude Code keeps a
  session under the directory it ran in, so the first message that holds the
  checkout does not resume the session opened in the repository: it is rebuilt
  from the conversation's record, as after a crossing between providers, and
  the session it starts is resumed from then on. A message whose checkout could
  not be readied does the same in the other direction.
- **She is told about it in every message.** Each message holding the checkout
  opens its prompt with a section, "Your checkout of the code", naming the
  branch, the commit and the path, and saying what she may do there: the reads
  above where the provider gives them, or, on a provider that gives none, that
  the turn has no tools to read it. The same section says the repository read
  block remains the way to cite exact evidence at a recorded commit, so a
  ruling that rests on exact wording still puts the file on the record. The
  commit is named afresh in each message, because the checkout can move
  between them. A message holding no checkout carries no such section.

No other role's conversation keeps one, and a checkout named for any other role
is refused before the provider is asked.

### What the management roles remember

The Lead Product Manager, the architect, and the development manager each keep a
memory of their own across conversations: short conclusions that should shape
how they work next time — how you read a reply, what this project's checks tend
to do, a mistake not to repeat, where a piece of work they are carrying stands.

**Every turn opens with what the agent remembers**, under "What you remember",
labelled as its own earlier conclusions rather than as evidence or instruction:
the canonical documents, the tracker, and what you say now all outrank a memory,
and the role is told that a memory they contradict is out of date. The turn
starts from a list of every memory the agent holds, one line each — its name,
its summary, what it is about, its size, and the date of its latest revision —
newest first and held to 12 KiB, with any older memories past that counted as
left out. Two kinds of memory follow the list in full, each saying why it was
given: those the role marked to load every turn, up to 4 KiB together, and
those whose subject — a work item, document, or path — the turn's message names
as a whole name, newest first up to 8 KiB together. A subject is named only as
a whole name, ignoring case: `yoyodyne-ifd.4` is named by "see
yoyodyne-ifd.4." but not by `yoyodyne-ifd.43` or `yoyodyne-ifd.4.1`. A memory
that would be given in full but whose bound is spent is listed only, and the
turn names it as such. Every other memory is listed only, so no turn starts
with more than 24 KiB of memory; the role loads one it needs by name, as
described below. What an agent's side threads concluded still
arrives in its own block, as before, and is not repeated here.

**Every turn also says how full the memory is**: how many of the 131,072 bytes
everything the agent knows takes up, and what percent that is, counting the side
threads' merges because the budget counts them too. From 80 percent full the turn
also warns the role to compact or retire notes before a write is refused, and
names its three largest notes by name and size.

**A turn records what it learned** by ending its reply with a `yoyodyne-memory`
block: `remember` records a memory or a new revision of one, `retire` takes one
out of the briefing and says why it stopped being true, and `compact` folds a
memory's earlier revisions into a shorter one that names them. Each write goes
through the same `agent-context` actions a side thread's merge does, so it is
redacted before it reaches the disk, held to the store's budget (at most four
writes a reply, 8 KiB each, 128 KiB for everything the agent knows), and recorded
with the conversation, turn, provider, model, account, and configuration that
wrote it.

Every write carries a `summary`: one line of at most 160 bytes saying what the
memory holds, which is how the memory is listed. A write that leaves it out keeps
the memory's current summary; a new memory, or one recorded before summaries
existed, is refused until a write gives one. A memory recorded before then is
read as it was written and listed by its first sentence, cut to 160 bytes and
said to be taken from its text, until the role next writes it. A write may also
set `every_turn` to mark the memory to be given in full on every turn, or to
`false` to take the mark off; left out, the mark stays as it was. Two more bounds
are held over what the agent knows after the write: the list of its memories,
one line each, at 12 KiB, and the memories marked for every turn at 4 KiB
together. A store already past one of these, because it was written before them,
may still retire, compact, or unmark its way back under, and may not grow.

A write the store refuses — past a bound, with no summary, compacting a revision
that does not exist — is told to the role on its next turn rather than failing
the reply. A note refused because the memory is full, or because the list or
the memories marked for every turn would pass their bound, is handed back to
the role in full on that turn, with its subject, saying it was not kept, so a
finding the note held is not lost with it; the role can make room and record it
again. You are told what was written as it happens, in the transcript and in
`--json` (`memories`):

```text
the Lead Product Manager recorded memory "checks-are-slow" (revision 1)
```

**A role loads a memory that is listed only** by naming it in the same
`yoyodyne-memory` block, as `{"action":"load","memory":"<name>"}`, with no other
field. Its full text is handed back before the message ends, under "Memories you
loaded", and the role answers from there. One block names at most ten memories,
besides its four writes; one message loads at most twice, and at most 32 KiB in
one load, loading in the order named and stopping at the first memory past that.
A name the role holds no memory by, and a memory past the 32 KiB, is told to it
as not loaded. Where a block both writes and loads, the writes are made first, so
a memory written and loaded together is given as just written. Loading changes
nothing that is kept, and what was loaded is given for that message only: a later
turn does not carry it, so a role loads it again or marks it for every turn. You
are told what was loaded, in the transcript and in `--json` (`memory_loads`):

```text
the architect loaded memory "deploy-notes" (revision 3, 1204 bytes)
```

**The conversation's record says a write happened and never what it said.** Each
write is one `memory.requested` event and then one `memory.recorded` or
`memory.failed`, carrying the memory's name and revision number; the text lives
only in the memory store, under the state root at
`projects/<product>/state/memory/<agent>.memory.jsonl`, because a copy in the
conversation record would be a second store. In the same way, each turn records
one `memory.briefed` event before it is sent, saying how many memories it
listed and naming each memory given in full with its revision, its size, and
why — "marked for every turn" or "named by the message" — and any that
qualified but were listed only because their bound was spent. Each memory a
reply asked to load is one `memory.loaded` event, with its name, the round of
loading within the message, and the revision and size handed back, or why it
was not loaded.

**Before compacting a provider session, the harness gives every role that keeps
memory one turn to save what it has learned.** The message says compaction is
next and what the new session will keep: the current repository and tracker
picture, recorded memories, and the newest 80 messages within 256 KiB. The role
records its conclusions through its usual `yoyodyne-memory` block, or replies
"Nothing to save." with no block. The harness records the memory writes before
rebuilding the session, and the conversation log says the save turn happened,
how many writes it recorded, and whether the role had nothing to save. The
transcript and `--json` (`compaction_saves`) say the same thing. If the provider
refuses the save request for size, the harness sets aside the unusable session
and retries the save once from the durable conversation record, with older
messages shortened. The retry keeps recorded memories and the save instructions;
it does not replay the waiting message. Its memory writes are recorded before
the waiting reply continues. Conclusions held only in the refused native
session cannot be recovered from that record.

A save turn or memory write that still fails leaves the waiting message
unanswered. The old session stays in place unless a size refusal already set
it aside; in that case the next turn rebuilds from the record. A memory-budget
refusal refuses only the write, reports the sizes and largest memories to the
role on its next turn, and lets the rebuild and waiting reply continue; so does a
write refused for carrying no summary. Program
managers receive this turn too; developers and reviewers, which keep no memory,
do not.

**`yoyo agent memory <name>` reads that history as text.** Every memory the
agent holds is listed with all of its revisions, newest first, each quoted as it
was written and followed by the summary it is listed by (or, for one recorded
before summaries, the line taken from its text), whether it is given in full on
every turn, and the invocation that wrote it — the conversation or
run and its turn, the provider, the model asked for and the one that answered,
the account, and the configuration — with the records it cites and, for a
compaction, the revisions it folded together. A retired memory says `(retired)`
beside its name and the revision that retired it says so, so nothing about its
state rests on colour or position. On a terminal the listing is dressed as
Markdown by the same renderer a reply is; under `NO_COLOR`, on a `dumb`
terminal, or into a pipe it is the same text undressed. `--json` carries the
store's records themselves. An agent with none gets one sentence saying so, a
line of the store that would not decode is listed under its own heading beside
what could be read, and a store that cannot be read at all is named as
unreadable rather than shown as empty.

**The developer and the reviewer are unchanged.** Neither keeps a memory: their
turns carry no memory briefing, their contracts do not describe the block, and a
reply from either that carries one is refused whole, with nothing recorded. Asked
what either remembers, `yoyo agent memory` says it keeps none.

### A program manager's lane

A [program manager](designs/program-manager.md) instance owns one tracker label,
its `lane`, and every tracker write it holds is confined to it. The confinement
is in the harness's authority table rather than in anything the role is sent,
and it is read from the tracker as each action runs.

- **A creation carries the lane label in the write that admits it**, whether or
  not the reply named it, with any other labels beside it. Its notes record the
  lane and the instance. A parent it names has to carry the lane label too.
- **Every other action is refused unless the item carries the lane label at the
  moment of the act.** A survey that showed the label earlier is not the item as
  it stands, so a listing that has moved does not widen the lane. An item the
  tracker will not describe counts as outside it.
- **The lane label is never removed by its owner.** A `label` removing it is
  refused. Taking an item out of a lane is the Lead Product Manager's or the
  development manager's act.
- **A lane item may be linked to wait on any item.** Linking an item outside the
  lane to wait on a lane item is refused.
- **A reparent needs the item and its new parent both in the lane.**
- **Priority inside the lane is the instance's to set freely.**

A lane admission is an admission, so it goes through
[`approvals.work_items`](configuration.md#what-reaches-the-queue) exactly as the
Lead Product Manager's does. At `human` the creation is not admitted. It is put to
you as a proposal with the lane named on the card, and approving it creates the
item in the lane. A proposal carries the title, description, goal, relevant goals, parent, and
class. Anything else the creation named, such as its priority, is listed in the
result for the instance to set once the item is admitted. At `automatic` it is
admitted against a goal you approved, through the same duplicate-admission guard
and the same done-condition check. A goal whose document nobody approved puts it
to you as a proposal instead. Close and retire are refused everywhere. An
instance configured with no lane has nothing inside one, so every one of its
tracker writes is refused.

### Tools and the program manager's log reads

A tool is a registered action the harness performs on a role's behalf from a
typed reply block. It is described once in trusted code: its parameters, bounds,
scope, gates and evidence framing. Each role's contract includes a generated
list of its granted tools before its configured persona and remit. Neither a
persona nor a remit grants a tool, and existing handler authority and admission
checks still apply. These are harness actions; provider inspection access stays
subject to its existing sandbox. A developer's or a reviewer's run is sent a shorter
list: only the tools a run carries out, which are filing a report and, for the
developer, proposing a change to a document. Reading or surveying work items is
part of a conversation and is not offered inside a run.

**One message has one budget, whichever tools it uses.** Each tool below has its
own limit on rounds a message, and every further provider turn a message takes
is decided in one place against what the whole message has spent: by default
at most 16 turns and 45 minutes, not counting time spent waiting out a provider
that refused, and each agent may set its own in its
[`time_limits`](configuration.md#how-long-an-agents-turns-and-calls-may-take). Once any tool reaches its own limit, the role gets one closing turn,
told that it is the last, to finish its answer, and no more, whichever tool it
asks for next. A request made after a limit is refused, shown with the reply,
and not answered with another paid turn; results the role has not yet seen wait
for its next message rather than being dropped. When the harness rather than the
role ends the answer, the reply says so in a line beginning "The harness stopped
answering this message", and the conversation's record gains a
`message.stopped` event with the reason, the turns taken, the time and the
spend.

The development manager and the program manager hold `log.read`. Either may request pass records, watch
transitions or scheduler output, the docket, a named run record, the usage-limit
log, the provider-outage record, and the record of the operator's hand steps and
messages of this product. It cannot request arbitrary
paths, tokens, memory, another agent's conversation records, or repository
content. Repository content uses the existing repository block, where the
program manager may also [search](#reading-the-repository-at-a-recorded-commit)
with `repository.search`.

````text
```yoyodyne-log
{"requests":[{"record":"watch","cursor":0,"max_bytes":4096}]}
```
````

Use `record` as `pass`, `watch`, `docket`, `run`, `usage-limit`,
`provider-outage`, or `intervention`. A run also requires its plain run
identifier in `name`. An intervention read returns `interventions.jsonl`, one
hand step or message per line ([counting your hand
steps](operations.md#counting-your-hand-steps)).
For the watch's process output, use `record: "watch"` and `name: "output"`:
the supervisor writes it at
`<state root>/projects/<product id>/state/scheduler.log`. An unnamed watch read
returns its recorded transitions in `watch.jsonl`. Pass reads return
`sweeps/sweeps.jsonl` under the same product directory. A home still laid out the
earlier way is read under `products/<product id>/` instead. None of these paths
is something a request can name: the kind chooses the file.

Every request supplies `max_bytes` from 1 to 49152 and a nonnegative byte
`cursor` at a record boundary, RFC3339 `since` and `until` values spanning at
most 24 hours, or both, which carries a window read on from the cursor. The
time window includes `since` and excludes `until`; records without a readable
timestamp require a cursor alone. A pass read may name a recurring task in
`task`, and then returns only that task's passes:

````text
```yoyodyne-log
{"requests":[{"record":"pass","task":"technical-health-pm","since":"2026-10-19T03:10:00-07:00","until":"2026-10-19T03:50:00-07:00","max_bytes":49152}]}
```
````

A reply may name six records, return at most 96 KiB in total, and retrieve logs
in at most two rounds of one message. Each request scans at most 8 MiB. Results
include `next_cursor`, bytes returned, the record's whole `size` when it was
read, any truncation, and, wherever the read stopped before the end, `next`:
the request to send for what follows, window and task included. A read returns
whole entries; one that reaches an entry that will not fit stops before it, and
the next read starts there. An entry longer than one read returns comes back in
parts. Each part's `part` says where in the entry it `start`s and how many bytes
of it are `remaining`, and its `next` carries on from the same cursor with an
`offset` into the entry. Offsets count bytes of the entry as returned, with
secrets already removed from the whole entry before it is cut, so no part
carries a secret or a piece of one. Single JSON records accept cursor zero or
their end, and are read in parts the same way. A pass entry returned in parts
also carries a `summary` on every part: the task, role and agent, when the pass
started and ended, and how it ended, so the first part alone says whether the
role ran. A read never comes back empty for want of room: where the reads before
it in the same reply have already returned the 96 KiB a reply may, it says so in
its `problem`, summarises a pass entry, and its `next` asks for the same entry
again. An entry longer than the 8 MiB one read scans cannot be returned even in
parts; the read says so, summarises a pass entry from what it scanned, and its
`next` starts after the entry. Missing records, forbidden names and symlinks are
refused.

The harness redacts the returned records before handing them back as untrusted
evidence in the same message. Each invocation records `tool.requested` followed
by `tool.performed` or `tool.refused`, with role, tool, bounds and measured bytes,
without copying returned content or request prose into the tool events. Scheduled
turns also name their pass so its tool use is discoverable in the conversation
record. A failed request audit prevents a read, and a failed result audit
withholds the evidence.

### Looking at one run, and checking a recovery's effect

`run.inspect` shows one run of this product as it stands, and `run.verify`
checks one expected state of it. The development manager holds both, the
architect holds `run.inspect` only, and the program manager holds both but may
use them only on the instance watching the `factory-flow` lane; any other call
is refused. Both are asked with one block, one run a request, at most four
requests a reply and two rounds a message:

````text
```yoyodyne-run
{"requests":[{"action":"inspect","run":"run-1a2b3c4d"},{"action":"verify","run":"run-1a2b3c4d","expect":"worker live"}]}
```
````

An inspection hands back the run record, cut at 48 KiB with the cut and the
whole size declared; the stamp the process holding the run's lease wrote beside
it; the run's worker and whether it is live, absent, or uncertain; whether the
run's branch and worktree are there, as the repository was asked; whether the
run still holds its work item and a developer slot or document landing; any wait
and what releases it; and the last continuation and the last refusal to
continue. For a run that stopped, it also hands back the whole reason it stopped
as `stop_reason`, apart from the record, so the record's cut never cuts it; a
reason over 16 KiB is cut with `stop_reason_cut` set and its whole size in
`stop_reason_bytes`. A pass's list of stopped runs gives each reason whole up to
1,000 bytes of its line; a longer one is cut there with the cut declared and the
run named, and `run.inspect` on that run reads the rest.

A worker is the process holding the run's lease. When a process takes a run's
lease it writes down its process number, the start time the operating system
reports for it, when the program running in it began, the build it runs, and
the run and the attempt it is making: in the stamp beside the lease at once,
and on the run record the first time it writes the record. Every process that
takes the run is a new attempt. Until the new attempt reaches the record, the
worker reads as uncertain. The worker is live only when the stamp and the
record name the same worker, a running process has that number and started
when the worker said it did, and that process is still running the program
that took the run. A number the operating system has since given to another
process reads as absent, never live.

The scheduler takes up a new build by replacing its program in place, which
keeps its process number and the start time the operating system reports, so
the program's own start time is what tells its earlier program apart. Every
program writes down when it began, under its process number, before it takes
any run, and every reader, in that process or any other, holds a worker to that
record: a worker from an earlier program in the process reads as absent. When
the scheduler starts, it also lets go of every run lease its earlier program
left, so nothing reads them as held, and writes on each such run that its
worker was an earlier program in the same process. That ends nothing: the run
is then a run with no worker. A process no program record is written for, a run
recorded before workers wrote down a start time, and one naming another process
without its program's start time read as uncertain, never live and never
absent. A worker still running the program that took the run, whose lease
nothing holds, reads as absent.

A verification names one expected state from this list and no other: worker
live, wait recorded, reservation released, continuation started, repair
started, rerun holds the item, integration completed, item given back, question
recorded, unresolved hold recorded. Any other refuses the whole block. It
answers met, not met, or unknown, with what was read and when. Whatever could
not be read makes the answer unknown, never met. Unresolved hold recorded
reads the hold `run.recover` writes, and continuation started reads a
continuation it asked for as unknown until the work session has taken it up.
Continuation started, repair started, and rerun holds the item count only what
was taken up after the run's latest stop: a repair, continuation, or later run
from before that stop answers not met, and the answer names when the run last
stopped and says nothing has started since. Item given back and question recorded are recorded by recovery actions this
build does not carry out yet, so they answer unknown.

Neither tool takes the run's lease: a reading is never a second owner of the
run. What comes back is redacted, handed back as untrusted evidence in the same
message, and audited like every tool.

### Observing the factory's health

`health.observe` takes a fresh observation of this product's health, and
`health.follow` reads the next part of what one observation left out. The
development manager, the architect, and the program manager hold both, and the
program manager may use them only on the instance watching the `factory-flow`
lane; any other call is refused. Both are asked with one block, at most two
requests a reply and three rounds a message:

````text
```yoyodyne-health
{"requests":[{"action":"observe"},{"action":"follow","observation":"health-20261016T151500Z-1a2b3c4d","cursor":"20"}]}
```
````

An observation may name the product, which must be the conversation's own, and
at most twenty runs to restrict its run conditions to. It is read from the
records as they stand when it is taken: the runs in flight and whether a process
is behind each, the work held after a stopped run, the finished runs whose
checkout the harness kept, the factory problems
`yoyo status` lists, the supervisor's record of the services, what each running
copy of a service recorded as it started, the merge queues' records, and the
pass records. It hands back
an identifier and the time it was taken; every one of those sources, with
whether it was read whole; each read failure; and every condition it found,
those needing a decision or an action first, then the legitimate waits, then
the finished runs whose checkout was kept. An item held because its approved
change is waiting its turn in a merge queue is one of the waits, with the
harness as what moves next, since nobody owes a decision on it. Once the queue
hands the change back, the development manager owes the decision: the item is
listed under its stopped run where the hand-back was recorded on the run, and
as an approved change the merge queue handed back where it is only on the
queue's own record. That is so when no single run answers for the failed
candidate, when the run no longer has what a repair needs, or when the queue set
the entry aside. If the queue's record cannot be read, the item stays listed as
a wait and says so. An entry whose step has run past its bound, or
whose merge GitHub will not make, is hers too, as a factory problem. A kept
checkout asks nothing of anybody and waits on nothing: the harness would not delete it because it holds
files or commits that exist nowhere else, and it stays until somebody saves or
discards them by hand. The condition says which run, where the checkout is, and
what it holds. A re-run decided on a stopped run whose item is parked is one of
the waits: the condition names the unparking as what releases it. A condition is known by the product, the run where it is a run's, and the
condition, so a newer run of an item is never the same condition as an older
stoppage of it. Each says when it was first seen, when last seen, and how many
passes it has been put to, read from the pass records; its classification; whose
it is; and what it needs, which for a wait is what releases it and what will
look at it again.

It also lists each service the supervisor hosts, and the supervisor: every
running copy with its build, its start time, and whether that build is the one
on disk; the search path the copy was started with and, for the scheduler and
the Slack sink, whether each provider command the configured agents launch is
found on it; and the configuration file the copy names, with whether it exists.
A copy on an old build, a copy beside the supervisor's, a provider command not
found, and a missing configuration file are each a condition.

It lists every entry each merge queue has not finished with, up to twenty, in
the order the queue works them, counting any past that: its place, its work
item, where it stands, what the queue is doing with it now (a named check, its
review, landing, waiting on GitHub), and the time that step began, in UTC and
in the machine's zone. An entry whose step has run past
`execution.merge_queue_step_overdue_after`, or whose merge GitHub will not make
by itself because a required check ended without passing, is marked, and is a
condition as well: a factory problem the development manager owns, saying what
the entry waits on and the commands that take it up again or hand it back. So is each
maintenance pass failure since your last pass that no finding has carried to a
role yet; the ones a finding carries are listed as delivered.

The scheduler and the supervisor are the exceptions about old builds. Each must
be on the newest installed build within 15 minutes of when the supervisor first
recorded it behind (the scheduler, past the time limit of a merge queue check it
waits out), so while the supervisor's record says it is within that limit, its
copy on an old build is not a condition. Past the limit it is a condition that
says it is still on the older build, the build the rest of the product is on,
since when, by when it was to move, and what holds it: the queue check by name,
a run not yet at a point where it can be paused, by its run and item, or a
restart that failed, with its reason.

A developer slot the scheduler left empty while ready work waited is a
condition too, needing an action: it carries the reason the scheduler recorded
— a hold on new work and who placed it, a rule keeping work out and which item
it kept out, a slot still counted as taken and for what, no eligible item and
why the first ready items were passed over, or that the reason is not known —
with since when and who moves it. Its identity is the reason's kind, so the same
reason recurs across passes and a different one is a new condition.
[The running line](operations.md#where-the-harness-stands-the-four-lines) says the same.

At most twenty conditions are rendered. The totals are exact whatever is
rendered, the identities left out are named, and a cursor is handed back;
`health.follow` with the observation and that cursor returns the next twenty.
An observation is kept for following for fifteen minutes, and a follow of an
older one is refused: observe again. An observation with a source not read
whole says so first, and is never said to be healthy or to have found nothing.

Before the first turn of every scheduled pass of the development manager, and
of the program manager instance watching the `factory-flow` lane, the harness
takes the same observation itself and puts it in the pass's message, whatever
the events since the pass's last one and however old the conversation's
briefing. The pass's record keeps the observation's identifier and the identity
of every condition it carried, which is what a later observation reads to say
when a condition was first seen and how often it has recurred.

The factory-flow instance's pass is also handed what no role can read for
itself: every pull request the harness opened that is still open, with the work
item or document it carries, its age, whether the forge says it can merge, and
its checks; and every document waiting to land, with its author, how long it
has waited, and what it waits for, beside which document landings are held and
by whom. A forge that could not be read is said as not known, never as an empty
list. The harness adds two kinds of stall to the pass's account as findings of
its own: a document with more than one open publication pull request, and every
document landing held for longer than three hours, naming the role whose
documents hold them.

A run carrying an unresolved recovery hold is reported as its own condition,
owned by the role the hold names and needing the hold's next action. So is a
run carrying a `run.recover` request whose write was not read back, owned by
the development manager.

Neither tool takes any lease or changes anything. What comes back is redacted,
handed back as untrusted evidence in the same message, and audited like every
tool.

### Carrying out a recovery decision on one run

`run.recover` carries out one of the development manager's recovery decisions
on one run. Only she holds it; the reply of any other role carrying the block
is refused. It is asked with one block, at most two requests a reply and two
rounds a message:

````text
```yoyodyne-recover
{"requests":[{"request":"dm-1016-1","run":"run-1a2b3c4d","observation":"health-20261016T151500Z-1a2b3c4d","expect_status":"running","expect_phase":"developing","action":"wait","reason":"a dependency was added while the developer worked","wait":{"on":"dependencies"}}]}
```
````

A request names an identifier she makes up and never uses again, the run, the
`health.observe` observation the decision rests on, the saved status and phase
she expects the run to have, optionally the stop she is answering as
`{"attempt":N,"at":"…"}`, one action, and why. The actions are one closed list:
continue, repair, rerun, finish the merge, wait, give the item back, record an
unresolved hold, ask the lead product manager, and release the reservation. A
hold also says who moves next, what that is, and when it is looked at again,
and names a managing role, never the operator. A wait says what it waits on,
and the one kind this build records is the run's item's dependencies closing.

The harness takes the run's lease and reads its record strictly under it before
it decides anything, and acts only if no other process holds the lease: a live
or uncertain worker keeps its run whatever its age. Then, at that moment, it
refuses the request where the run is not at the status and phase she expected,
where a later stop has replaced the one she answered, where the observation is
more than fifteen minutes old or is not kept, and where the action does not fit
the run as it stands. Each action reads what it rests on as it acts:

- **continue** records a request for the work session to take the same run up
  from its recorded phase, in its own branch, worktree and session. It is
  refused for a run that has ended, for one the pipeline cannot take up from
  its record, and while the run's item still waits on unfinished work. A
  watching `yoyo work` session takes it up at its next pull, beside the runs a
  redeploy put down, and says why in what it started.
- **finish the merge** records a request for the work session to finish the
  integration of an approved change the environment stopped short of its
  promotion. The work session's carry-out of recorded decisions makes it
  through the same resumer `yoyo triage resume` uses, with that resumer's
  checks, at the first pull that can take it, including in a session started
  after the request was accepted. It is found from the run's own record, so it
  needs no docket entry, and a wait she records about the same run beside it
  does not set it aside; any other decision about the run recorded after the
  request does. While it waits for the intake hold, the operator's pause, or a
  free developer slot, what it waits on is written onto the request and noted
  on the item. A refusal there is written onto the request and noted on the
  item, and it is not tried again until she asks again.
- **wait** records a dependency wait at the phase the run was interrupted at. It
  is refused when the item waits on nothing, and for a run interrupted inside
  its integration or with its promotion recorded: that run is owed the
  settlement of its integration, which reconciliation makes and a wait would
  hide. The run keeps its item, branch,
  worktree, session and every counter, and gives back its developer slot,
  because the wait is written; a watching session continues it at the first
  pull after that work closes.
- **record an unresolved hold** writes the hold. A run carrying one is not
  settled by `yoyo reconcile` or by the claim audit, however long it sits, and
  every health observation reports it until something later replaces it.
- **release the reservation** is refused for every run in this build. A run in
  flight is continued, waits, or is held. A run that has ended holds no
  developer slot and no files, because both are counted only from runs still in
  flight, and `run.verify` "reservation released" reads met for it; if its item
  is still claimed after the stop, that claim is given back by giving the item
  back. The answer says all of this.
- **repair**, **rerun**, **give the item back** and **ask the lead product
  manager** are refused as not yet built, naming stopped-run recovery
  (yoyodyne-ifd.428.99), which builds them.

Every request is answered applied, refused or unknown, with what was done or
why not, whose move comes next and what it is, and the `run.verify` expected
state that checks the effect. Applied means the change was written with the
request, in one write, and read back; it does not mean the run recovered. Refused
means nothing was changed, the run's record included. Unknown means the write
could not be read back. Nobody acts on that run until a later request — a
repeat of the same one is the plainest — has the harness read it back under the
lease, which it does before anything else. A repeat with the same identifier
and content is answered from the record without acting again, even while
another process holds the run. One with the same identifier and other content is
refused.

The request's identifiers and closed values are audited like every tool; its
reason and a hold's sentences are kept on the run's record with the request,
which is where `run.inspect` shows them.

### A program manager's lane report

A [program manager](designs/program-manager.md) keeps one report on its lane: a
short summary of how the lane is going, what remains, and what is blocking it.
Nobody is sent it. The operator and the other roles read it when they choose.

**It opens with three lists, ahead of its summary**: what the instance
completed in the last 24 hours, what it handed off to another agent in that
time, and what is blocked on a human. Every surface shows them first, as lists
with one line per entry naming its item by what it is, so the layout never
depends on how the instance wrote its summary. The first two are not written by
the instance: the read model derives them from its recorded acts. **Completed**
is the items it admitted, or that carry its lane's label, that closed in those
24 hours, and its own reports, amendments, and exchanges decided or answered in
them. **Handed off** is the items its passes admitted, each to a developer, or
to the role whose conversation the item names; the reports it filed, to the
role each is for, or the Lead Product Manager; the amendments it proposed, to
the document's owner; and the exchanges it asked, to the role that answers. It
names an agent and never a person.

**Blocked on a human** is the instance's own list, and holds only what needs
the operator himself. Each entry names the `item` where there is one, `what`
the operator must do, its `reason` from the ownership registry's closed list —
`fundamental-intent`, `credential`, `repository-setting`, `protected-file`,
`human-gate`, `own-hold`, or `diverged-history`, each said in plain words in
[what comes back to you](reporting.md#who-reads-them-and-what-became-of-each-one)
— the waiting record his act is recorded on as `cites` (a report, an
amendment, or a directive), and `since` when, as a UTC time. An entry under
`credential` also names the secret or account only you hold, in `credential`
(`{"needs": "secret" or "account", "what": "..."}`); one without it, and one
whose step needs only read access to an outside system, is refused on its own,
and the program manager reports the missing capability to the Lead Product
Manager instead. **An entry stays
until his act is recorded on that record**, never dropped for its age: the
harness carries it from version to version, so a later report that leaves it
out does not remove it. A report's entry is cleared once the report's latest
handling no longer says it needs the operator, an amendment's once it is
decided, and a directive's once it is resolved, withdrawn, or resolved into
what carries it. Each entry is also on [the "Needs a human"
line](operations.md#where-the-harness-stands-the-four-lines), once per item
however many passes or instances name it, as a `blocked-on-a-human` entry the
operator moves; the registry names the Lead Product Manager instead for an
entry whose reason is not on the list.

**It is rewritten whole by one block.** A program manager's reply ends with a
`yoyodyne-lane-report` block, which carries four fields and nothing else:

```text
{"blocked_on_a_human":[{"item":"yoyodyne-ifd.9","what":"renew the forge token","reason":"credential",
   "credential":{"needs":"secret","what":"the forge token"},"cites":"report-7","since":"2026-10-12T16:40:00Z"}],
 "summary":"where the lane stands","remaining":["what is still to do"],
 "blockers":[{"what":"what is blocked","waiting_on":"product-manager","cites":"report-8"}]}
```

`blocked_on_a_human` may be left out, which writes no new entry and removes
none. `remaining` is a list, and so is `blockers`. An empty list says nothing
remains, or nothing is blocking. Each blocker names `what` is blocked,
`waiting_on` (the mover it waits for), and `cites` (the identifier of the
request, report, amendment, or exchange the instance raised about it). The
mover comes from the read model's own vocabulary, narrowed to the movers a lane
can wait on: `product-manager`, `development-manager`, `architect`, `harness`,
`forge`, or `provider`. The operator is not one: what waits on him is a
Blocked on a human entry, and a blocker naming him is refused. What each
citation resolves to decides whether the instance reads as blocked: only an
open record of its own does, or an open Blocked on a human entry, and the rest
are shown as claims with the reason ([the instance's
status](operations.md#where-the-harness-stands-the-four-lines)).

The report is kept under the state root at
`projects/<product>/state/program-managers/<agent>/report.json`. Beside it,
`history.jsonl` holds the last fifty versions, oldest first. Each version is
numbered, and each is stamped with the conversation and turn that wrote it.
Where a recurring task's pass woke that turn, the stamp also names the pass, as
the task and its firing number (`factory-watch#12`). A fifty-first version drops
the oldest. The numbering keeps counting. The report is never in the repository,
which is public, and never in the memory store. The report is bounded at 16 KiB
and redacted before it is written, with the same values every durable record is
redacted against. The dashboard's program managers section opens the current
version on a card and writes nothing
([opening a program manager's report](operations.md#opening-a-program-managers-report)).

**A malformed block is refused whole, and the turn goes on.** A block over the
bound, a block missing a field, a block with a field the report does not have,
and a blocker waiting on anybody outside those six movers are all refused.
Nothing is written, so the report before it still stands. The refusal is
recorded in the conversation's log as `lane_report.refused`. The operator is
told on the transcript, and `--json` carries it under `lane_report`. The program
manager is told why on its next turn. Where a recurring task's pass woke the
turn, the refusal is written onto the pass's record, which is what
[`yoyo sweeps`](operations.md#reading-what-the-recurring-tasks-found) reads. A block that lands is recorded as `lane_report.recorded`, with
its version number. Neither event copies the report's text.

**A bad Blocked on a human entry is refused on its own.** An entry with no
reason from the closed list, with no time it began, citing no report,
amendment, or directive on record, or citing one on which the operator's act is
already recorded is left out, and the rest of the report is written. The
program manager is told which entries were left out and why on its next turn,
and a pass's record names them beside its other problems. A record that could
not be read refuses nothing, and carries every entry forward.

**Only the program manager may write one.** Writing a lane report is
`lane-report.write`, which only the program manager's bundle holds. The block
in any other role's reply is refused like any block a role has no authority
for: the turn fails, and nothing is written. No other contract describes the
block.

### A program manager's post-mortems of stopped runs

A program manager's pass that is handed stopped runs post-mortems every one,
grouped by cause. A cause is three things the harness reads off the run
record: the stop cause the record prints, the class it was stopped in (the
work, a bound on the work, or something outside the work), and the step it
stopped at. The pass's message lists each cause it was handed, with how many
stops it has had once this pass's are counted, the report it already cites,
and whether it is owed one. It ends with the stops to count, ready to copy.
The instance ends its reply with one block:

```text
{"stops":[{"run":"run-…","stopped_at":"2026-10-17T15:04:05Z"}],"reports":[{"cause":"check-time-limit/bound/checking","fault":"bound","remedy":"what to change","account":"what happened"}],"notes":[{"report":"report-…","note":"the correction"}]}
```

fenced as `yoyodyne-stop-causes`. Each stop is counted once, by its run and the
moment it stopped, against the cause the harness read when it handed the stop
over. A stop the pass was not handed is refused, and one already counted adds
nothing, so a pass run again after it failed counts nothing twice. A report is
the post-mortem of a cause: whether the bound, the work, or the environment was
at fault, the remedy, and what happened. The harness files it at `warning` with
the cause's count and runs, and attaches it to the cause. A cause gets one
report. While it stands, a second is refused and the digest carries the count
against it instead. Once the Lead Product Manager has handled it, a new report
naming the handled one is taken after three more stops, or at once after a stop
of priority 0 work. A filed report is never changed: a note is kept beside it
as a correction. The result names, for the digest, each cause with its count
and the report it cites.

The record is kept under the state root at
`projects/<product>/state/program-managers/<agent>/stop-causes.jsonl` and is
only appended to. A stop whose run record later names a different cause is
moved by a new entry naming it. Only the program manager holds
`stop-cause.record`; the block in any other role's reply is refused like any
block a role has no authority for.

### Asking a program manager for a pass

A program manager instance with no `triggers` passes only when asked, and any
instance may be asked between its own passes. The operator asks with
`yoyo agent pass <agent>`; the Lead Product Manager asks by ending a reply with
one block:

```text
{"agent":"technical-health-pm","focus":{"area":"test quality"}}
```

under a `yoyodyne-pass-request` fence. `focus` is optional: one `area` the
instance's remit lists, or up to ten repository `paths`, never both. The harness
records the request as hers, with her conversation and turn, and tells her on
her next turn that nothing has run yet. The scheduler takes the request at its
next pull, and the pass it takes records the request and who asked; `yoyo
status` shows under the instance whether the request is waiting, taken,
completed, or failed, and since when
([a program manager instance's passes](configuration.md#a-program-manager-instances-passes)).
An agent that is not a configured program manager instance, or a focus naming
both an area and paths, is refused and nothing is recorded.

**Only the Lead Product Manager may ask from a conversation.** Asking is
`pass.request`, which only her bundle holds. The block in any other role's reply
is refused like any block a role has no authority for, and a role that wants a
pass asks her for one.

### What a program manager's pass opens with, and what it files

A [program manager](designs/program-manager.md)'s pass is woken with the product
as the read model has it. It is read fresh for each pass, from the same records
`yoyo status` and the dashboard show, because the instance's conversation is
resumed rather than opened and what it was told when it opened is old. The
pass's first message carries six things, as counts rather than listings:

- the standing: the four lines of `yoyo status`, each counted;
- the throughput windows, today and the last seven days;
- the capacity state: developer slots in use, and anything the provider is
  holding or has parked;
- the triage docket: how many stopped runs wait on the development manager, how
  many of them are critical, and how long the oldest has waited;
- the reports pile: how many reports are unhandled, how old the oldest is, and
  how many are critical;
- one line for each other program manager: its name, its lane, its status, and
  the ids of its open requests.

Where a count is not enough, the reply may ask for one query in full, with a
`yoyodyne-readmodel` block naming it:

```text
{"query":"docket"}
```

The queries are `standing`, `throughput`, `capacity`, `docket`, `reports`,
`program-managers`, and `lane-report`, which names the instance as `"agent"`.
The answer comes back in the same reply, as a further round of it, as the read
model's own record in JSON. Past 96 KiB the answer is cut, and the reply says
where. A block naming two queries, a reply with two blocks, and a name that is
not a query are each refused with the list of queries. The refusal comes back
in the same round, so the instance can ask again. One message asks at most two
queries. Only the program manager holds `readmodel.read`; the block in any
other role's reply is refused like any block a role has no authority for.

What the pass has to say outside its lane goes to the Lead Product Manager as
one digest, filed in its report block, and she decides it with her `handle`
action. [What comes back to you](reporting.md#a-program-managers-digest) has
its shape and what refuses one.

### Roles asking each other things

A question one role cannot answer itself used to cost you one of two things:
relaying it between two conversations by hand, or a whole work-item cycle. Now
the role asks directly and the harness carries it. The Lead Product Manager asking the
architect *what does this goal cost, and what am I missing?* before it orders the
backlog, and the architect asking the Lead Product Manager *if we sacrifice some
performance, is that an unacceptable trade-off from the user's standpoint?*
before it settles a design, are the two cases it exists for. They are one
mechanism with the parties swapped, and everything below holds identically in
both directions.

Three things are true of every exchange, and each is enforced rather than asked
for:

- **It is durable and visible.** An exchange is a record of its own under the
  product's state, written before each round is taken, and `yoyo exchange list`
  and `yoyo exchange show <id>` read the whole thread. Two roles cannot say
  anything to each other that you cannot read afterwards, which is the
  no-side-conversations property traceability implies. The conversation that
  asked tells you at the time as well, and where the project reports to Slack
  each round arrives in a thread of its own.
- **It is judgment-only.** The answering role receives bounded evidence and may
  inspect through its backend's read-only tools where supported. Its advice
  grants no verification or authority. An answer reaching for any harness block at all is
  refused whole and the asker is told its question went unanswered. Work that
  needs something verified is still commissioned as bounded developer work.
- **It is decisionless.** No authority moves through an ask. Nothing an answering
  role says admits work, orders a backlog, edits a document, or resolves
  anything, and decisions still land as amendments, proposals, and directives.

```sh
./bin/yoyo exchange list           # every exchange, the open ones first, with what each cost
./bin/yoyo exchange show <id>      # one exchange in full: every question and every answer
./bin/yoyo exchange list --json    # the records themselves, for a script
```

The channel runs between the three roles that hold judgement about the product —
the Lead Product Manager, the architect, and the development manager — and the
[program manager](designs/program-manager.md), whose requests to the architect
and the development manager are asks rather than acts. Each end is its own
capability, `exchange.ask` to put a question and `exchange.answer` to be put one,
and every role on the channel holds both. The developer
and the reviewer are not on it: their judgement is exercised inside a run,
against a change and a worktree, and an opinion from either with none of that in
front of it is worth less than the round it would cost.

The answer comes back inside the reply you were already waiting for, as a further
round of it, and the asking role then either asks again in the same thread or
closes it with what it took from the exchange. Closing is the ordinary ending,
and the role that asked can close one from any conversation of its own, not only
the one it asked from; the role that answered cannot. A thread waits on the
answering role only while a question in it has no answer: once answered, nothing
that waits on open questions, such as an epic, waits on it. One nobody closed is
closed by [the maintenance sweep](operations.md#recovering-interrupted-runs) once every work item it names
is closed, and its record says so.

**You are not on the channel, and an ask names you only for a reason on your
closed list.** A role may write `"role": "operator"` with `"operator_reason"`
set to a reason on that list — `fundamental-intent` for a change to what the
goals admit or refuse, `credential` for a credential or account only a person
holds, `repository-setting` for a forge or repository setting the harness's
token cannot change, `protected-file` for a file beyond every grant,
`human-gate` for a step the work item reserves for a person, `own-hold` for
lifting a hold or pause you placed yourself, or `diverged-history` for saying
which history is right when a target branch has diverged from the forge — and
with a report at `warning` severity or above in the same
reply, addressed to no role, asking it. Under `credential` the ask also names
the secret or account only you hold, in `"credential"`; one that does not, or
whose step needs only read access to an outside system, is refused with the
rung to use instead. That report is what reaches you, in [the
pile you read](reporting.md#what-agents-report-and-where-it-reaches-you) and the
summaries built from it; the ask opens no exchange, the question is listed with
the reply as well, and the role carries on without an answer. An ask of you with
no such report is refused, because nothing would carry it to you. One that names you without
such a reason is refused and handed back to the role with the rung it takes the
question to instead — the development manager for a developer, the Lead Product
Manager or the architect for the development manager, the Lead Product Manager
for a program manager or the architect — and the rest of its reply is carried
out.

**Every exchange is opened with a hard limit on rounds**, which is
[`exchange.max_rounds`](configuration.md#how-long-one-role-may-ask-another) and defaults
to ten. The limit is copied onto the exchange as it opens and is durable with it,
so neither a process dying nor an edit to the configuration lengthens a thread
that is already running long. Reaching it is not a silent cutoff: the exchange
closes as unresolved and is escalated to you as a report at warning severity,
naming what the two roles did not settle. That is the one way this fails — two
judgement models deferring to each other politely for ever — and a limit that
ended the conversation quietly would hide exactly the case worth seeing.

**A thread one process died in the middle of is picked up by the next sweep
rather than left dangling.** A round is written down before the answering role is
invoked, so a harness killed between the two leaves a round asked and never
answered — which looks identical, in the record, to a round somebody is taking
right now. What tells them apart is a lease: one exchange takes its rounds one at
a time, held by the process taking them, and the operating system drops it when
that process exits. So [`yoyo reconcile`](operations.md#recovering-interrupted-runs)
finds the exchange free, closes the dead round saying which process was carrying
it, and leaves the thread open with its remaining rounds. The round stays spent,
because it was: a cap a crash could reset is not a cap. The same sweep closes a
thread that spent every round it was given and was never asked again — which is
where the cap would otherwise never fire, since it fires when somebody asks past
it — and tells you about that one exactly as an exhausted exchange is always
reported. The sweep asks nobody anything: recovering from a lost process is never
a reason to start a round nobody asked for.

**A bound on how many exchanges have a round open at once is derived and not yet
enforced.** The sweep works out, from the records and the leases, how many
threads the product could carry — four, not configurable — and which ones are
past it; that reading is in `yoyo reconcile --json` under `supervision`, marked
`queued`. **Nothing acts on it today.** The path that actually takes a round is
the conversation's own ask, and it does not consult the bound, so five roles
asking at once produce five open rounds and none of them waits. The reading
arrives ahead of the thing that would use it: the bound becomes real when the
half of the loop that wakes roles and takes rounds on their behalf lands, and
until then it is a number to look at rather than a limit you are running under.

It is derived early because the case nobody designs is a morning on which several
roles each decide they need one more judgment before they can proceed, each of
them a provider invocation beside the runs already being paid for — and seeing
that in the record is what tells you whether the bound is set anywhere near
right before anything is held back by it.

**A question carries the records it names.** The role being asked cannot read
the harness's own stores, and the repository does not say whether a proposed
change was decided or a document landed, so a question naming none of them is
answered from nothing authoritative. An ask's `refers` list names the records a
round rests on — an `amendment`, a `work-item`, a `document`, a `run`, a
`report`, or a `turn` of either party's own conversation (`chat-…#12`). A
`document`, such as a goal or a design, has to be named with the revision the
asker read, because a question about wording that has since changed cannot
otherwise be told apart from one about the wording as it stands. Anything else
may be named without one, and a work item has none: the harness records when it
read the item for the round instead, so an answer given against an older state
of the item can still be found. When the round is delivered the
harness reads every one from its own stores, redacts it, and attaches it to the
round, saying where it came from, the revision or commit it reflects, and when it
was observed in local time; both roles are shown the same attachments, whichever
provider each runs on, and `yoyo exchange show` lists what each round carried.
An amendment is attached as three separate states — the proposal, the decision,
and how far its publication has got — and a proposal with no decision is shown
as undecided and unpublished whatever anybody said about it. Each round names its
own records: a follow-up's are read afresh, and nothing named earlier is carried
again unless it is named again.

Every attachment is bounded — at most 8 KiB a record and 32 KiB a round, with a
cut declared and the whole size named, and a record the round had no room for
listed by name — and framed as evidence of what the record held, never as an
instruction. The round always goes. A record that cannot be supplied is said so
beside the question, naming what to do about it: no such record (the asker
mends the name), moved since the revision named (the current one is attached
with both revisions named), a store that could not be read (tried once more in
the same delivery first; a store that fails in two rounds of one exchange is
reported to the development manager), or refused because an exchange never
sees it — an agent's memory, a credential, a provider's session, another
product's record, or a conversation neither party holds. Nothing an attachment
says gives either role any authority, and an exchange being answered or closed
says nothing about whether the records it carried are decided or done.

**An ask the harness cannot read costs the reply nothing else.** A question
that is malformed, or that names a document without its revision, is not put to
anybody. Everything else in the same reply — memory writes, tracker actions,
reports, the other blocks — is carried out exactly as it would have been without
it, and the role that asked is told in the same message what was wrong, so it
can correct the block and send it again. The reply lists the question among the blocks refused alone, and a recurring
pass's record says it was handed back.
A role that may not ask at all is still refused for carrying the block, readable
or not.

**A question can name what it was asked against.** The records an exchange's
opening question names, with the revisions that were read, are also what it is
judged stale against. What that buys is that a question answered against wording
that has since changed can be found afterwards instead of being read as though
nothing had moved. If it is ever reported, it is
reported and nothing else: the exchange is not stopped, closed, or held back,
because a change to a goal's wording is frequently not a change to the question,
for the reason
[staleness reports rather than decides](artifacts.md#what-a-change-upstream-leaves-stale)
everywhere else. What it produces is a reason to tell the role that asked.

**What is recorded today is what a question rests on; the comparison is not yet
wired.** `yoyo reconcile` derives staleness from the references and whatever it
has been told the current revisions are, and it is told none, so every reference
comes back in `--json` named as unjudged rather than as unmoved — which is the
honest answer and not a finding about the goal. Silence is not evidence that
something held still, so a reference nothing current is known about is never
counted as one that has not moved. Feeding it the revisions is what turns this
from a record into a report.

**What an exchange cost is reported beside the rounds it took**, wherever one is
read. Rounds alone say how long a conversation went on and cost alone says what
it came to; the question you actually have — was that worth it — is answerable
only from the two together.

It is also in what the harness spent altogether, rather than only beside its own
rounds. [`yoyo status --spend`](operations.md#following-a-run-a-conversation-or-a-branch-review)
counts each round on the day it was answered, alongside the runs, conversations,
and branch reviews of that day, and [`yoyo cost`](reporting.md#what-the-work-cost)
carries the exchanges into its total on a row of their own rather than into any
item's price. What the record holds is the product, the repository, the two roles,
and the conversation the asker spoke from — nothing that says which piece of work
the question was for — and the conversation is no stand-in for one, since a role
stays in the same conversation across everything it discusses. That is also why
the membership above matters here: the roles on this channel own documents,
queues, or a lane, and the two that work inside a run are not on it.

The development manager is given one more thing: the **triage docket**, the work
that has stopped moving. It reaches that conversation the way the backlog
reaches the Lead Product Manager's — carried in the context rather than by you
noticing something went quiet. What she is shown is a window onto it, described
below: the live entries, one per stopped run, every stoppage nobody has decided
before any she has, oldest first with anything critical ahead, and a count of
what did not fit.

**A scheduled sweep carries it too.** The context is built when her conversation
opens, and a [recurring task](configuration.md#recurring-tasks)'s pass resumes
that conversation rather than opening it, so the docket she held was the one
from whenever the conversation began. Stoppages otherwise reached her one per
delivery, and a pass between deliveries saw none: on 2026-09-25 three of her
sweeps ran after an approved change stopped waiting on her, and decided nothing
about it or the two that stopped after it. So every firing of a development
manager's task — a summons from the intake brake included — builds the docket
again and puts it in the message that wakes her, in the same listing her
conversation carries, whether or not anything was delivered since her last turn.

Each continuation turn carries the next slice in that order, with entries
already delivered on the pass left out. Decisions and closed work are read
again between turns. A pass cannot end complete while live entries remain
undelivered. A stoppage she decided to wait on, while its wait still stands,
asks nothing of her and never counts as undelivered: it is listed where there
is room, and only once the wait runs out does it hold a pass open. If its turn bound or a provider refusal ends it first, its record
counts those entries and names the oldest. The next pass starts with those
unread entries before showing entries an earlier pass already delivered.

**What she is shown is a window onto the docket, not the docket.** The docket
is a log that only grows, and a conversation has a budget. So each picture she
is given, and each pass's message, lists at most 25 entries, within a fixed
size, chosen like this. Only live entries are in it: entries whose work item is
still open, and that nobody has decided about, whose decision has lapsed, or
whose decision the harness was stopped carrying out. One entry of a closed item
is live too: one whose decision was refused because the item is closed, until
she decides something else about it. Whether an item is closed
is read from the tracker as the window is built. If the tracker cannot be read,
nothing is left out, and the window says so. A stopped run is listed once, with
its other docketings beneath it, and says how long it has waited since it was
first docketed. A scheduled pass first lists the live entries its earlier slices
or a previous pass did not reach, in their saved order. Among the remaining
entries, every stoppage nobody has decided comes before any entry whose
decision is recorded, however the harness was stopped carrying that decision
out. Among the undecided, critical entries come first: an item a role raised as
unmeetable, and a Lead Product Manager's decision about a run still in flight.
After them come the oldest stoppages. The decided entries come last, where
there is room: first those stopped by a condition that will not clear on its own,
then those waiting on a condition that will. The fixed size is shared among the
entries listed, so the window lists 25 whenever the docket holds more than 25.
An entry longer than its share is cut, and says where. The window says how many
live entries it did not list, how many of those are already decided, how long
the oldest of those has waited, and how many entries it left out because their
work is closed. It
walks the docket the way
[the report pile](reporting.md#who-reads-them-and-what-became-of-each-one) is
walked. Where the last window stopped is recorded per product, beside the
docket, and the next window starts past it and goes back to the oldest when it
reaches the end. Her conversation and her task's passes share that position, so
an entry one window had no room for is the first thing the next one lists,
whether it comes from a pass, a refresh, or a new conversation. On 2026-09-25
the window listed the newest entries on the log instead: eleven of them, mostly
on closed items. Twelve stopped runs waited behind them for between seven and
thirty-six days. On 2026-09-26 the window held four entries, all already decided
and waiting on a gate, while 29 stoppages waited on her decision:
[the diagnosis](diagnoses/yoyodyne-ifd-428-38-decided-entries-filled-the-docket-window.md)
has the details.

Four things put an item on it. A run stops with
its change still there, an approved publication does not finish, dispatch
declines to start an item whose stated prerequisites the tree does not meet, and
a developer or a reviewer says the item cannot be met as it stands.

The last is the only entry that is a judgement rather than an observation, and
the only one raised before anything has been spent failing. Either role can say
it in the round it reached — the developer as a landing outcome, the reviewer as
a verdict — and the run ends there with nothing integrated and the item parked
until its owner amends it and releases it, or she retires the raise. What she is
being asked for is a decision about the item rather than about a change: replan,
park, resequence, or redirect, and then what becomes of the raising run's change
once the item is amended — [deciding what becomes of stopped
work](#deciding-what-becomes-of-stopped-work) says how a raise is decided.
`docs/work.md` says what each role writes to raise one.

A stopped run reaches the docket by either of two routes. Most of them end on a
durable blocker, which dockets itself as the run stops, or which a `yoyo
reconcile` sweep records and dockets for a run whose process died. The rest died
before anything could record one — a push the remote refused, a backend that
broke mid-attempt — and those are docketed on the reason they gave for dying,
once the run is terminal and the change it made is still on its branch or in its
worktree. The two are one class because they are one fact to whoever reads them:
the work is still there and nothing is going to pick it up on its own.

A death is docketed as it happens and is never found later by a scan, which is
the one place the two routes differ. A blocker is a durable classification the
sweep can re-derive from any record that carries one; a death is a shape every
terminal failed run with a surviving branch has, so re-deriving it would fill
this section with settled work from months back and push the stoppages you have
to decide about off the end of it.

An unfinished publication is docketed too: one the harness already recorded as
outstanding — a merge the forge dropped, or one it performed that could not be
confirmed — and one that has simply been sitting unmerged past
`triage.stuck_merge_age`, unless an update of it is due and
[the epics the operator named](operations.md#which-epics-the-factory-works-on)
refuse that update. A merge the forge is still holding is never docketed
as only that: its entry carries the checks the last reconcile sweep read — which
failed and on what files, and how far behind its target the head is — or says
that no sweep has read them yet. A red one rarely stays queued long enough to
be docketed at all, because the sweep brings a head that fell behind its target
up to date and hands back one whose own change fails
([operations](operations.md#recovering-interrupted-runs)). Nor does any other
merge stay queued past that age: the sweep then asks the forge why it has not
merged, withdraws it, and dockets the run as a stopped run whose line says what
the forge reports holding it and what would let it land. A repair decided on it
brings the kept change up to date with the target and queues the merge again,
where the run can be replayed; the line names the re-run where it cannot.

Each entry carries the evidence rather than a summary of it: the blocker in the
words it was recorded in — or, for a death that recorded none, the failure the
run gave, labelled as what it is so nobody goes to the item for words nobody
wrote there — the reviewer's own findings, the check that was
failing and what it printed, the branch and worktree that were preserved and
whether they still exist, the developer session the run was working in, what the
forge says about the merge, and the counters
saying how many review rounds the item has accumulated against the configured
cap and what a repair grant would be worth. A decision made without those last
ones is a decision the cap then contradicts. The session is on the entry because
a decision turns on it: a repair carries it on, and a re-run discards it along
with whatever it left uncommitted — which is most of what there is to decide
about a run [a stall stopped](#deciding-what-becomes-of-stopped-work), where the
entry says outright that the session is resumable and what continuing it costs.

It carries what triage has already decided about the item too, joined from the
durable record the guards spend and refuse against at the moment the docket is
read rather than frozen into the entry when the work stopped: the repair grants,
re-runs, and merge re-arms recorded beside the caps that refuse the next one,
what a grant came to and whether the round cap cut it down, what the item now
stands committed to, and which of those decisions the harness has carried out.
Where a further decision would be refused, the entry says so and says which
budget refuses it. Where the harness tried to carry a decision out and a gate
stopped it, the entry says that too — which gate, what it said, and what would
clear it — so a decision recorded days ago and still not fired is visible on the
entry rather than only in the silence. That is what stops a decision already recorded from reading
as an entry nobody has looked at — the reading that had one authorized recovery
decided a second time, and then paid for by a round-trip on every docket after
it.

An entry states that something stopped; it decides nothing, and nothing decides
it for the development manager. Docketing is keyed to what stopped, so a run
that dockets its own ending and a sweep that settles it afterwards produce one
entry between them, and a run that is merely parked — waiting out a usage limit,
held by a directive, or paused by you — is never docketed at all, because it is
owed a continuation rather than a decision.

**An entry is one per stopped run.** One run can be docketed more than once on
the same stoppage — it stops on a blocker, and a later scan finds the
publication it left sitting unmerged behind it; a role's escalation and the
stoppage it ended the run on — and those are one question. So the docket she
reads holds one live entry for the run: the account recorded last, with every
other open docketing of that run kept beneath it whole — its blocker, findings,
failing check, branch and worktree, session, and what was decided about it,
everything the entry would carry listed on its own — rather than listed beside
it. One decision settles the
whole entry, including what is folded beneath it. The log keeps every record, and
the fold is made wherever the docket is built, so the sweep folds the repeats
already standing the first time it runs. On 2026-09-25 the docket held 62 open
entries for 38 items, yoyodyne-ifd.362 six times. A different run of the same
item is different stopped work and is its own entry.

**A decision closes the entry it settled**, which is the other half of that
lifecycle: an entry is created where work stops and closed where somebody
decides. The docket is rebuilt from the durable records at every scan, so an
entry nothing closed came back on every docket after it — and four of the seven
decisions that settle a stoppage spend no budget, so nothing the harness reads could tell a stoppage
somebody had settled from one nobody had looked at. The decision is recorded
beside the entry rather than over it: the entry stays on the log, which is what
stops the same stoppage being docketed a second time from the same records, and
what a reader is shown is the join of the two. So the docket in that
conversation is the stoppages nobody has decided about, and a settled one is
neither listed there nor delivered again.

**An entry closes with its item.** Every entry is about a work item, and a
closed item asks nobody anything, so when the item is closed or retired the
harness closes the entries standing for it, recording the decision
`item-closed`, who closed the item and how, and when. That is every class but
one: an unfinished publication asks about a merge the forge holds rather than
about the item, which closes as its change is integrated while the merge can
still be dropped or stuck afterwards. So that entry stays until the publication
settles or the development manager decides it, `rearm` included. A run whose
change lands, and the Lead Product Manager's `close` and `retire`, close the item's
entries in the same act, and the Lead Product Manager is told how many. Every `yoyo
reconcile` sweep lists the items the tracker holds as closed and closes any
entry still standing for one. That catches an item closed by some other hand,
the merge a sweep settles among them, and the entries left standing from before
this existed. The sweep reports how many it closed (`closed_with_item` in
`--json`). Nothing did this
before. On 2026-09-25, 125 of the docket's 187 open entries were for closed
items: stoppages settled by a re-run that landed, or by the item closing for
any other reason, that stayed on the docket and crowded live ones out of the
bounded listing the development manager is shown.

**An earlier run's entry closes once a later run of the item holds or lands
its approved change.** An item worked more than once leaves each earlier
stopped run on the docket. Once a later run of the same item, started after the
earlier one and aimed at the same target branch, holds a change the reviewer
approved with its branch still there, or has had that change promoted (landed
on the target, or put in a pull request for the forge to merge), every docket build
closes the earlier run's entries: the one saying it stopped, or died before it
started, its escalation, and its unfinished publication. The closure records the decision `superseded by a later
run`, a reason naming both runs and what the later one did, and that the
harness decided it from the run records. The reason says the later run landed
its change only where that is confirmed, naming the commit on the target branch,
or the merge commit of a pull request the forge has merged. A later run whose
change went to a pull request the forge has not merged yet is described by that
pull request, as waiting for the forge to merge it, and one that has not been
promoted yet by the branch holding its approved change. A wait standing over the entry gives way to
it; any other decision she made stands. An earlier run stays on the docket when
no later run has been approved or landed, whatever change it kept; when it
started after the landing; and when it landed its own change, unless that
change was handed back for a fresh run. The closure is permanent: if the later
run's approved change then fails to merge, that later run is docketed on its own
account, and the earlier runs do not come back.

**What closing does not do is silence the same work stopping again.** A repair
continues the run that stopped, so a repaired run that dies again is a fresh
stoppage under the identifier the settled entry carries — and it is docketed,
because what the decision settled was the stoppage rather than the run. The scan
compares the two: work that stopped after the decision about it goes back on the
docket with the blocker it stopped on this time — and is delivered into her
conversation by the watching pass as the first stoppage was, since the record of
that delivery is about the stoppage it delivered and not the run — and work
nothing has happened to since stays settled. **A decision to `wait` is the one that lapses rather than
settling anything**: it says nothing is to be done yet — the forge still has the
merge, or the stopped run is waiting on something that moves without her — so
the entry comes back once it has been sitting there for another
[`triage.stuck_merge_age`](configuration.md#triage-thresholds), carrying what
was decided last time so whoever gets it knows they have seen it. Until it comes
back it is still listed, last, after every entry nobody has decided, saying until
when, and the line counting what the docket could not list says how many of
those are waits; once the wait runs out it is among the undecided again, at the
age it had when it first stopped. A wait that names the work it waits on has no
such window, and comes back when that work is closed instead, as the next
section says. Neither kind comes back once the harness has taken the stopped
work on itself — resumed its integration, continued it at its checks or after a
stall, or confirmed its merge — or a later run of the item has held or landed
its approved change: the harness's own closure replaces the wait, so
a merge finished on her request does not return to her when the wait would have
run out. **A repair or
a re-run the harness tried to carry out and could not comes back the same way**:
the entry is listed again carrying the decision she made and the gate that
stopped it — which gate, what it said, and what would clear it — so a decision
she recorded that is not happening is read as exactly that rather than as a
stoppage nobody has looked at. What it asks of her is the gate; deciding the
same stoppage again is what the budgets refuse. One waiting on a gate that
clears by itself — your pause, your intake hold, a full harness — is listed
worded as waiting, and it leaves the docket again the moment the decision
fires, whichever hand fires it. [Recording a decision is what causes
it](#deciding-what-becomes-of-stopped-work) says what fires one.

Finding a publication nobody merged is a scan rather than an event, because
nothing happening is not something anything can be present for. Three things
scan: `yoyo reconcile`, opening a development manager conversation, and a
firing of one of her recurring tasks. Only the last runs on a schedule, and only
where a project configured one, so the configured age is a floor rather than a
promise about when the entry appears.

### Deciding what becomes of stopped work

An entry decides nothing, and the development manager is the role that does. It
records one decision per entry, on the work item, through a `triage` action that
names the run the entry is about: `repair` hands the item another bounded go at
the change it has, `rerun` runs it again as a fresh run, from the change the
stopped run kept where its branch is still there, `rescope` splits out
what was refused as out of scope, `rearm` repeats a merge the forge dropped —
or arms one nothing ever asked the forge for, which is also answered by
`rerun` — `wait` says nothing is to be done yet, `escalate` hands it up the
escalation ladder (to the Lead Product Manager or the architect, or to you for a
reason on your closed list), and
`retire-raise` ends a raise its owner's amendment made moot, and
`retire-kept-change` has the harness close the pull request a closed item's run
left open, keeping its branch, before the week after which the harness does
that by itself. Two more answer
the re-run claim a fresh run spent where the harness could not prove that run
bought nothing: `give-back-claim` gives it back, so her re-run decision is
carried out again, and `leave-claim-spent` leaves it spent. Each names the item
and that fresh run, and the harness carries a give-back out at its next pull
or by `yoyo triage give-back` — see [a re-run claim spent on a run that bought
nothing](operations.md#recovering-interrupted-runs). A stopped
document publication is decided on its run rather than its work item, so none of
those is recorded on it, though the run is recorded against a work item (the one
its revision names, or the one the harness filed for it) where its start, stops,
and end are noted: its entry names the run, the document and its pull request, and she answers it with
`retry`, which lands the same confirmed text through a fresh run and closes the
stopped run's pull request, or `retire`, which closes the pull request with her
reason, each naming the run and no `id` — see [writing a document from a
conversation](artifacts.md#writing-a-document-from-a-conversation). A clean-up
of a finished run that the maintenance pass handed her, after it failed the same
way on three passes in a row, is decided on its run too: `retry-cleanup` has the
next pass try it again rather than wait out its day, and `stop-cleanup` has the
harness never try it again and takes the run off the dashboard's leftovers of
finished work, each naming the run the report names, with her reason, and no
`id` — see [the maintenance pass](operations.md#the-supervisors-maintenance-pass).
One more, `stop`, is about a run that has not stopped yet: it names a run still in flight
whose work is superseded, narrowed, or mis-launched, with the item doing the work
instead as `superseded_by` where there is one, and the harness asks that run to
stop as it is recorded — the request your `/stop` writes, made in her name. The
run ends cancelled at its next boundary with its change preserved and its slot
freed, and it is docketed already closed by her decision, so it never reaches her
as a question. The entry says the item is superseded and by what, and the item is
not pulled again while the stop is its latest decision and the stopped run's
change is preserved. A `stop` naming a run that has already ended is refused.
**A stop decides one stoppage**, the one it causes. A run that passes its last
boundary before it reads the request, and then stops for another reason — a
failed review, say — reached a stoppage the stop never reached: it is docketed as
an undecided entry naming both the stop she asked for and what actually stopped
the run, and it waits on her decision like any other. `proceed` is the other
answer about a run in flight: it lets the run finish, asks nothing of it, and
records that she looked. Both answer the one docket entry that is about a run
still going — the Lead Product Manager's decision that its item is superseded,
narrowed, or to be retired, which that role records with an `inflight` action and
the harness dockets for her at once, ahead of the stoppages, with where the run
stands; either decision closes it, and `proceed` is refused on a run that has
already ended, as a stop is. The decision
lands in the item's notes, so the next reader of a run that stopped finds the
reasoning beside the evidence rather than deciding it a second time, and it
closes the entry it settled — a repair, a re-run, or a re-scope closes the
run's own entries, whichever of the stopped run, the run that died before it
claimed, and the escalation a role raised from it the run carries, and the
unfinished publication's entry too, because a decision about a run answers the
whole run and its pull request is not put to her a second time; retiring a raise
closes the raise's; a re-arm closes the unfinished publication's entry for good; a wait
closes any of them, the run's own entries and the publication's alike, only
until the entry has been sitting there as long again, or until the work item it
names is closed; and an escalation closes
all of them, because an escalated item is waiting on the role or the person it
was handed to and none of it is hers to decide until they answer. Those are the entries a decision answers; what it
closes is the run's whole live entry, so a decision that answers any of a run's
open entries closes the rest of them with it, and a re-run decided on a stopped
run settles the stuck publication folded beneath it too. Every decision but `wait` closes its entry for good,
and what puts one of those back on the docket is the same work stopping again
rather than anything about the decision. Two entries name no run. An item the
tree is not ready for is closed by no decision of hers but by the harness: every
pull reads the item again, and takes the entry off once the item asks for nothing
the tree lacks, has left the backlog, or has been restated — in which case it is
docketed again in its new words. An attempt that never became a run is closed by
the harness too, once its item is dispatched again: the next time the docket is
built after a run of that item is recorded as starting, the attempt is closed
with a note naming that run, because what became of the item is that run's to
say, and it is docketed on its own if it stops. An attempt whose item has not
been dispatched since stays; like every entry, it also closes when its item does,
and the same refusal met again later is docketed again. Where she wants to decide
one before then, `wait` and `escalate` may name the item and no run — waiting is
the usual answer to a refusal the next dispatch will clear, such as a dirty
primary checkout, which is no reason on your closed list, and escalating is
held to the ladder exactly as below. Either lands on the item as a note or a blocker and closes the item's
open attempts; neither spends anything, and no other decision may leave out the
run.

**A wait that names nothing to wait on leaves a decided repair or re-run
standing.** One decision stands per run, and a later one replaces the earlier —
except here. Where a repair or re-run she decided about the run has not been
carried out yet, usually because it is waiting for a developer slot, a `wait`
with no `waits_on` is waiting for exactly that, so the repair or re-run stays
the decision on the item's record and the harness still carries it out. What
she is told as she records the wait says so, and says what to record instead if
she meant the wait to cancel it: a wait naming the work item it waits on, a
`rescope`, or an `escalate`, each of which replaces it. Whatever she records
that does replace a repair or re-run not yet carried out, what she is told says
that too: which one it replaced, decided when, that the harness will not now
carry it out, and that she decides it again if she meant it to stand. The
decision is one per run whichever of the run's entries she was answering, so a
wait naming work that she records about a run's pull request ends a re-run she
decided about the same run's stoppage. While such a decision
waits to be carried out, the run's pull request is not listed to her again as
an unfinished publication either; it comes back only if the harness is refused
carrying the decision out, or once it has been carried out and the publication
is still stuck.

**A wait can name the work it depends on.** Some stoppages can only wait on
admitted work that is days away — a fix that has to merge first, or a recovery
still being built — and a wait that came back every
[`triage.stuck_merge_age`](configuration.md#triage-thresholds) put the same
stoppages back in front of her undecided, with nothing changed, so every sweep
recorded the same decisions again. So a `wait` may carry `waits_on`, naming the
work item it depends on:

```text
{"action":"triage","id":"yoyodyne-ifd.209.31","run":"run-…","decision":"wait","waits_on":"yoyodyne-ifd.433.22","reason":"the claim died on the tracker write that work fixes; nothing to do until it lands"}
```

The entry then stays off the docket, listed last as a wait saying which item it
waits on, for as long as that item is open, however long that takes. When the
item is closed or retired, the next thing that closes entries with their items —
the close or retire itself, a run landing it, or a `yoyo reconcile` sweep — puts
the entry back on her docket, once, saying which work landed and what she
decided before; whatever she decides then stands as any decision does. Nothing
waits for that to happen: her docket, the item's hold, and `yoyo status` each
ask the tracker whether the named item is closed as they are read, so from the
moment it is, her docket lists the stoppage as a question again with a line
saying which item closed and when, and the hold says the same and that her
decision is owed. Where the tracker cannot say whether the item is closed, the
hold says that rather than that the stoppage still waits. The
named item has to be one the tracker holds as unfinished and not the item the
stoppage is about: a wait on closed work would come straight back, and one on an
item the tracker cannot read would never come back, so either is refused and
nothing is recorded. Nor may it be the stopped item's own parent or any item
above it: an item cannot close while work under it is still open, so such a
wait could never end, and the refusal names the item and the line of parents
that makes it so. A wait of that shape recorded before this refusal existed is
put back on her docket by the next `yoyo reconcile` sweep, as a stoppage needing
a new decision, with her earlier reasoning and why the wait could never end; the
item's hold already reads it that way, and `yoyo status` counts it as awaiting
her decision. Nor may it be any other item that still has open child items, such
as a whole area of work: it closes only once all of that work is done, so the
wait would keep the stoppage off her docket for as long as the area runs. The
refusal names the item and its open children and says to wait on the specific
item the stoppage depends on instead. A wait of that shape recorded before this
refusal existed is put back on her docket by the next `yoyo reconcile` sweep in
the same way, saying the item still has open work under it; until that sweep,
the item's hold still reads it as a wait. A wait that names nothing keeps the
window. While such a
wait stands, [`yoyo status`](operations.md#where-the-harness-stands-the-four-lines)
counts the item as waiting on admitted work rather than as awaiting her
decision, and counts it as awaiting her decision again once the work is closed.
A wait naming work can also be recorded on an attempt that never became a run.

**An item a role raised as unmeetable is decided with two of these, and a
repair is not one of them.** The run that raised it did not stop: it succeeded
at saying the item cannot be met as it stands, parked the item, and left what it
had written on its branch. There is no stopped run for a repair to continue, so
`repair` on a raise is refused before anything is spent, in a sentence naming
the two decisions that apply. What ends the raise is the item's owner: the Lead
Product Manager amends the item and releases the raise's parking, and that
release also clears the blocked status left while the raise stood — the
escalation that followed it, most often — so a pull can select the item. What
becomes of the raising run's change is the development manager's. `rerun` starts
the item again from that change where its branch still stands: the fresh
worktree is cut from the target branch as every worktree is, and what the
raising run's branch carries past the target is applied to it, uncommitted,
before the developer is invoked, so the fresh run's change is judged whole
against the target and the run records the commit it started from. It is
carried out like any re-run, by the pass or by `yoyo triage rerun`, once the
owner has released the parking — asked for while the raise's parking stands, it
is refused with nothing spent, and asking again after the release carries out
the same decision — and the item is held from a fresh pull until it starts. A
change that conflicts with the target is merged in with its conflict markers
left in the files that conflict, and its developer is told which files to
resolve; only a change Git cannot merge at all ends that run, before its
developer starts. `retire-raise` is for when the amendment makes that change moot:
it spends nothing, is carried out as it is recorded, lifts the parking the raise
placed and no other, clears the blocked status the raise left, closes the
raise's entry, and the item starts from the target branch at its next pull. A
pull that reaches a released item before she has decided either starts it from
the target branch too. On 2026-09-27 yoyodyne-ifd.437.13 cost a repair grant, a
re-run, and two escalations because none of this existed: the repair and the
re-run were each refused at carry-out for want of a stopped run, and once its
owner had amended and released it the item still read blocked.

**It also lands as a record the harness reads**: the decision, the stoppage it
settles, the reasoning verbatim, and where it was recorded, on the item's durable
triage record. That is what the verbs below carry out, and why a decision
requires its `reason`: before it existed, `yoyo triage rerun` took the reasoning
as a `--reason` flag and recorded it as the development manager's — an
attribution nobody in that role wrote.

**The run a decision names has to be that item's own stopped work.** The harness
reads the run's record and refuses a decision whose run was made for a different
item, before any budget is spent and before anything is written down. That is
weaker than asking whether the run is on the docket — an entry may have been cut
from a bounded listing, and refusing a decision for that would refuse exactly the
oldest stoppages nobody has got to yet — and it catches what a docket of several
entries actually produces: two of them read across each other, putting each
decision's reasoning onto the other item, where it reads as a settled judgement
about a change that item never made. A run the harness has no record of is
refused the same way, since nothing then says the decision is about that item's
stoppage at all.

Six of the eight the harness holds to more than a note. **A repair, a re-run,
and a re-arm each spend the item's durable budget as they are recorded**, and are
refused once it is gone — the refusal names every budget that refused, what each
has spent, and the ceiling that would permit the decision.
A repair and a re-run are each once per item, and a re-arm once per publication
— a second of any of them is an escalation rather than a larger budget — and past the
[review-round cap](configuration.md#what-one-work-item-has-been-given) even
the first is refused.

**The eighth decision is `cross`, and it is what she does about that refusal
without waking you.** It raises the budget the refusal named to exactly the
ceiling that refusal quoted — one more than the item has spent against it — it
takes the reason it is being crossed for, and it is bounded to five per item;
past those five, or for any ceiling beyond that, the cap is yours again and
the refusal says so. Each crossing is recorded on the item beside the cap and the
crossing number, and reported to you in the channel at `warning` severity as it
happens — a veto by reading rather than a request, because every override
recorded in the week to 2026-09-06 was granted, most within minutes, and the step
through you was latency rather than judgement. A crossing carrying no
justification is refused outright, which is the condition the delegation rests
on.

What is still yours is
[`yoyo triage override`](configuration.md#crossing-a-cap-the-operator-decides-to-cross),
in your name and with your reason: any ceiling, any budget, and lifting one
entirely. **Nothing crosses a cap except a recorded crossing**, and the refusal
prints her own crossing with the budget already in it, because naming the remedy
without naming the verb sent two overrides into the item's notes instead, where
no guard reads them and where the resubmitted decision met the identical refusal.
Where both of a decision's budgets are spent it prints one crossing for each and
says both are needed, because crossing one and meeting the other is what cost two
override sittings minutes apart on each of two items. **Past her five, a raise is
the Lead Product Manager's to grant**, as the architect ruled: the refusal sends
the development manager to escalate the item to her, and she records up to five
more raises for it with the `grant` action, each the same size as one crossing
and each with her reason. The harness carries a grant out as she records it and
tells you afterwards in the channel, stating what the item has cost so far, which
the grant records beside her reason; you are never asked. No role raises an item
past ten in all, and the refusal says so: such an item is rewritten or split, or
closed. **A merge
re-arm is bounded once per publication** rather than by the rounds, because it
buys no round at all and because what it repeats is one merge request the
reviewer's verdict already authorized: an item that published three times has
three separate budgets, and a second drop of one publication is an escalation
rather than another re-arm. **An escalation names whom it goes to, and climbs
[the escalation ladder](designs/ownership-and-the-operator.md#the-escalation-ladder)**:
`"to": "product-manager"` hands it to the Lead Product Manager on the item's
intent, and `"to": "architect"` to the architect on its design. **It names you
only for a reason on your closed list**, given as `"operator_reason"`:
`fundamental-intent`, `credential`, `repository-setting`, `protected-file`,
`human-gate`, `own-hold`, or `diverged-history`, the seven described in
[roles asking each other things](#roles-asking-each-other-things).
Under `credential` it also says which secret or account only you hold, in
`"credential"`: `{"needs": "secret" or "account", "what": "..."}`; a step that
needs only read access to an outside system is refused as yours and goes to
the Lead Product Manager as a missing capability to admit.
One that names you without one of them — and one that leaves out `"to"`, which
names you — is refused with the rung to use instead: nothing is recorded and the
item is not blocked. A raise past the five the development manager may record
herself is not yours either: she escalates it with `"to": "product-manager"`,
and an escalation to you carrying `"hand": "cap-crossing"` is refused with that
path. One recorded that way before the Lead Product Manager could grant a raise
is listed under her as the one deciding, with nothing for you to type, and is
not among the decisions listed as needing your hand.
**An escalation is a durable blocker on the item and a
report at `warning` severity or above**, in the same reply, addressed with
`"for"` to the role it goes to, which puts it on that role's list and in front
of its next pass; one to you reaches [the pile you
read](reporting.md#what-agents-report-and-where-it-reaches-you). Prose alone is
not an escalation, and the harness refuses one carrying no such report rather
than blocking an item nobody was told about. An escalation to you is
[a finding that needs your hand](operations.md#where-a-finding-that-needs-your-hand-goes):
it is said to you directly once, and named under `Needs a human` on
`yoyo status` while it stands as the decision on the item's latest stopped run.
One to a role is that role's, and is never on your line. **A `retire-raise` lifts the raise's own parking and the blocked status it
left, and closes the raise's entry**, as it is recorded, as the paragraph on
raises above says. `rescope` and `wait` are the two that are a note and
nothing else — a re-scope's real work is the child item it creates beside the
note, and a wait asks for nothing at all.

**A decision whose write fails after the budget is spent says so, rather than
saying it changed nothing.** The spend is durable the moment it is recorded and
the note onto the item comes after it, so a tracker that times out in between
leaves an action that half happened — and the result reports it as one: it names
the spend as landed and not to be made again, and says whether the write reached
the item, which it settles by reading the item back and saying what it found or
saying plainly that it could not. What it looks for is what that decision would
have left: the note for the seven that write one, and for an escalation
the blocker itself, since blocking sets the item's status as well as recording
the reason — and an item that was already blocked when the decision was asked for
settles nothing, because that blocker is somebody else's. A crossing is settled
the same way, naming the cap it already moved rather than a spend: the cap is
raised on the durable record before the note is written, and a crossing reported
as having changed nothing is one asked for again, at the cost of another of the
five. A decision that spends
nothing — an escalation, a re-scope, a wait, a retired raise — has no spend to name, and a write of
one that cannot be confirmed is reported the same way rather than as a failure:
it says it did not finish and that what it may have changed is not settled,
because the harness not knowing is not the same claim as nothing having happened. That distinction is not cosmetic: on
2026-09-06 a re-run of yoyodyne-ifd.142 was reported as having changed nothing
while its spend had already landed, and what stopped the same decision being
asked for a second time was the cap refusing it rather than anything anybody was
told.

Recording a decision is not carrying it out, and three of the eight now have an
action that does; a fourth, `retire-raise`, needs none, because it is carried
out as it is recorded. Two are the opposite answers to a run that stopped: `yoyo
triage rerun` starts the item over in a fresh run, from the change the stopped
run kept where its branch is still there, and `yoyo triage repair` continues the
run that stopped on the change it already has. The third, `yoyo triage rearm`, is
about a publication rather than a run: it repeats the merge request the forge
dropped. A fourth action, `yoyo triage resume`, carries out no decision at all,
and [the paragraph on it below](#resuming-an-approved-change-the-environment-stopped)
says why there is none to carry out.

Neither of the first two waits on being typed. A watching `yoyo work` session
fires a recorded repair or re-run itself, oldest decision first and as many per
pull as there are developer slots for them — ahead of fresh work of any
priority where it builds on a change a run already wrote and kept, and otherwise
ahead of ready work at its item's priority or below and behind any ready work of
a higher priority than its item
([how work flows](work.md#letting-the-harness-choose-the-work) says why) —
through these same two actions and under every condition
each of them asks — so
recording the decision is what causes it, and the verbs are what fires one *now*
rather than at the next pull. A re-arm is not typed either, whether of a merge
the forge dropped or of a request nothing ever asked the forge to merge — the
pass makes it itself through `yoyo triage rearm`'s own action, on every pull,
outside the developer slots since it is one merge request rather than a run, and
not while your pause or intake hold stands, which is written onto the item as
what it waits on. Every refusal is written onto the item's own triage record and shown on the
docket entry the development manager reads, naming which gate refused and what
would clear it, so a decision that cannot be carried out says so where she is
already looking. A re-run of a run the docket holds no stoppage
of, such as a re-run the harness cancelled on its way out, is carried out as
well, by starting the item again from the target branch. A repair of such a run
cannot be, and its refusal is shown on the item's entries, labelled with the
run, naming the re-run that would apply instead.
A decision no pass has attempted a poll interval after it
was recorded is written there too, as unattempted with why, so none is ever
silently passed over. One whose item is parked, or is
[outside the epics you named](operations.md#which-epics-the-factory-works-on),
is written there at once as waiting on that instead. Before that existed, thirty-three items stood decided and
unfired, some for days, because the only executor was somebody typing one of these
two commands.

`yoyo triage rerun <run-id>` starts a fresh run of the item whose stopped run the
docket entry names — the case where the ground moved under a change that was
never wrong — or whose raise it names, once the item's owner has released it. It
also takes a run the docket never held, such as a re-run the harness cancelled before
it took its item. **Where that run's branch is still there, whatever stopped it, the
fresh run starts from the change it kept**: the worktree is cut from the target
branch as every worktree is, what the branch carries past the target is applied
to it uncommitted before the developer is invoked, and the run records the
commit it started from. So a change that was finished and stopped only on
something outside the work, such as a refused push, is carried forward rather
than written again. Where the branch is gone, the fresh run starts from the
target branch. Where the kept change conflicts with the target, it is merged in
anyway with its conflict markers left in the files that conflict, the run
records those files, and the developer is told to resolve them and not to
commit; a change Git cannot merge at all ends the run before the developer
starts, saying why. It takes the run and nothing else: why the run exists is read from
the recorded decision and cites it, so the account is one you can check.
**Your hold on intake applies to it**,
because the harness is the one choosing here and the exemption for an item named
by hand is yours rather than the development manager's.

Four things refuse it. The stopped run has to be really over — terminal, and
still standing on whichever of the two put it on the docket: its blocker, or, for
a run that died before anything recorded one, the change it left behind — or,
for a raise, the raise itself, with the item no longer parked by it. Either
way that is read from the run's own record rather than from the docket entry. A
run the docket never held only has to have ended: it was never docketed because
it left neither a blocker nor a change behind, so asking for one could only
refuse what the development manager decided. A run the harness holds no record
of is refused, naming the docket. One stoppage is re-run once, and a run the
docket never held counts as one, claimed under the key the docket would have
given it. The work item has to be one a run
may start on — open or blocked, with nothing it depends on outstanding. Blocked
counts because stopping the run is what blocked it, so re-entry supersedes that
blocker rather than waiting for somebody to remember to reopen the item; what
still refuses is unfinished work the item waits for. And a decision of the
development manager's has to be there to carry out: a re-run decision recorded
about *this* stoppage, which the harness finds on the durable record or refuses
naming what is missing. Deciding one spends the item's re-run budget in the same
write, and each decision authorizes one re-run, so what has already been carried
out is read back against what was decided. A stoppage nobody decided this about
is refused, so is one decided otherwise, and so is one whose decision has already
been acted on — a second stoppage of an item that was
already run again needs somebody to decide about *that* stoppage, which past the
once-per-item cap means an escalation rather than a bigger budget. The harness
will not start a run attributed to a decision that does not exist, or to one that
was about something else.

**Every one of the four is asked before anything is claimed**, so a refused
re-run costs the stoppage nothing and says what would make it stop refusing.
That matters most for the item's own state: the budget is spent by claiming it
rather than by running anything, so a refusal made after the claim would be the
decision defeating itself on exactly the blocked items it exists for — refused
once for the status, and refused again by the once-only guard for a run that
never happened. A refusal the fresh run meets past the claim gives the claim
back for the same reason: it reserved no run, so nothing was done on the claim,
and asking again once it no longer refuses carries out the same decision.

**A harness with no free developer refuses nothing at all.** Two developers
happening to be busy at that second is not an argument about the work, and it
stops being true on its own, so a carry-out that meets it waits rather than
failing: it says what it is waiting on, claims nothing, and leaves the
authorization standing until it is carried out or the development manager
withdraws it. Ask again once a slot frees and the same decision runs — and
meanwhile the item is open work [the scheduler pulls
from](work.md#letting-the-harness-choose-the-work), so the work can reach a developer
without this being asked again. The last slot can also go between the reading
and the reservation; a claim taken for a run the reservation then refused is
given back, because that run provably never started.

**A pause that arrives in that same window costs the stoppage nothing either.**
Pausing everything, a directive nobody has settled, work the item has been made
to wait on, and a held intake are all read where the fresh run would start, and
each of them stops it before anything is reserved or claimed. The claim taken for
it is given back and the carry-out says which pause it met; lift that pause and
ask again, and the same decision runs.

What that stopped run preserved is kept until the fresh run integrates and
retired explicitly then — removed, and the removal written onto the stopped run's
own record so `/status` and the docket stop advertising a branch and a worktree
that are gone. Anything that could not be retired is recorded as kept and why; a
branch whose work nothing promoted is never deleted, so what survives is
discoverable rather than orphaned. The pull request that stopped run published is
retired with them: the fresh run's promotion is what its work landed by, so the
request is closed with that vehicle named and the remote branch it published is
deleted, and the forge's open list stops showing it as pending work.

The worktree alone has one other way of going, on a stoppage nobody re-ran: once
enough later runs have settled past it, the [convergence
sweep](operations.md#recovering-interrupted-runs) unregisters the checkout so a
machine's worktree registrations stay bounded. It records that removal the same
way, and it takes nothing — the branch is untouched, and whatever the developer
left uncommitted is recorded on `refs/yoyodyne/preserved-work/<run-id>`, named on
the run's record, before the directory goes. What it costs is `/continue` on that
run, which needs the checkout itself; `/rerun`, the branch, and the preserved
work are all still there.

Guidance the development manager left on the item — what the preserved branch
holds, what is worth cherry-picking rather than writing again — reaches the
developer of the fresh run the way everything in an item's notes does. Nothing
special carries it, deliberately: notes are not evidence for a [protected-path
grant](configuration.md#protected-paths-in-a-developers-change), so
guidance that travels this way can never widen what the re-run is allowed to
change.

`yoyo triage repair <run-id>` is the other one, and it is the answer to the
opposite case: the change is nearly
right and the run ran out of attempts. It starts nothing over. The stopped run
goes on — same branch, same worktree, the developer session that already holds
the context, and the reviewer's findings handed back exactly as they were
written, with her decision and reason and what the item gained since
([what a repair is given](work.md#what-a-repair-is-given)) — under the grant the development manager already recorded. Deciding
`repair` is what takes that grant and sizes it; this reads that record for what
it is worth and hands the run exactly that, so it can never give a run more
attempts than the round cap let the item have. Like a re-run it takes no
reasoning: what the run and the item record as why it is going again is the
decision itself, read from that record and citing the conversation and turn it
was recorded on, and a stoppage with no repair decision recorded about it is
refused naming the missing record. **Your hold on intake applies to
this too**, for the same reason it applies to a re-run.

**A stall is the second thing it continues, and it is charged nothing.** A run
whose provider [the harness stopped on time](operations.md#when-a-provider-stalls-or-runs-out-of-budget)
before anything was ever returned to its developer — a stream gone silent, or a
total budget run out, in the run's first attempt — is settled by the reconciling
sweep half an hour later and docketed like any other stoppage. Its entry says the
developer session is preserved and names it, because that is what separates the
two verbs here: a repair carries that session on at the point it stalled, and a
re-run discards it along with whatever the stalled attempt left uncommitted in
the worktree. The continuation counts no review round and no repair attempt, as a
stall judges nothing; what it spends is the grant the decision spent when it was
recorded, so one decision still buys one continuation. It is the one continuation
the preserved worktree does not have to hold a change for — a first attempt
stopped early may never have written anything, and an empty worktree is exactly
what the attempt it is owed starts from. A stall at the review or the checks,
after the attempt finished, is continued at that step instead: the entry says
so, the review is asked again on the change the run has with no developer
invoked, and the branch is kept — so the worktree does have to hold that change,
as it does for any repair. A first stall — a stream gone silent, or a session
whose total budget ran out — does not wait on you at all, including when it
interrupts a repair already underway. After
the sweep settles it, the harness continues it itself, once, at a watching
session's next pull with a developer slot free, in the same session and at the
same step, and closes the entry in its own name. The interrupted repair keeps
its findings or failing check and the attempt already counted; continuing it
adds no repair attempt, review round, or grant. What reaches you is a run that
is stopped that way again after that continuation, including during repair,
or a continuation the harness refused for the state of the worktree — see
[what a stall is owed](operations.md#when-a-provider-stalls-or-runs-out-of-budget).

**It supersedes the blocker rather than needing you to remember to.** The run
that stopped blocked its item and recorded the blocker on its own state, which
`/status`, `yoyo reconcile`, and the docket all read as the fact that it stopped.
Re-entry clears both as it happens: the item is put back with the decision
recorded on it, and the run's blocker is cleared onto the continuation that
supersedes it, keeping the words it was recorded in. So a repair does not need
the reopening a re-run does.

Seven things refuse it, and every one of them is asked before either of those
writes, so a refused re-entry leaves the grant exactly where it was. The stopped
run has to be really over. **It must not be an approved change the environment
stopped**: a run whose record carries an integration stop is refused first,
ahead of everything else — an approving verdict can carry findings disposed of as out of
scope, and a repair re-entered on those would spend a grant to have an approved change
repaired — and the refusal is one sentence saying the change is approved, what
stopped it and at which step, and that `yoyo triage resume <run-id>` is what it
needs once the cause has cleared. That is the same sentence the docket entry
carries and the channel line ends on, so wherever you read about the stop, you
are sent to the same command — while the run's branch is there, which the
resume needs. The refusal asks the repository for it by the look and the rule
the docket asks, and once the branch is gone it says so, with what was found of
the worktree, and that a re-run is the way on, which is what the docket entry
and `yoyo status` then say too. The channel line asks the same way as it says
the stop, so a sink catching the stop up after the branch was deleted ends it
on the branch being gone and the re-run rather than on a resume that would
refuse. It has to have recorded a failure that was actually
returned to its developer — findings, a failing check, refused paths, or a
replay conflict, which a run records before it stops on one — or be the stall
above, which returned none because the harness stopped it; a run whose provider
kept refusing is neither, and has no attempt to carry on with. The item must
not be closed or waiting on other work. A grant of the development manager's has
to be there and not already carried out. **The preserved worktree has to be
as the harness left it**: what a continued developer is handed back is whatever is
in that worktree, so a HEAD that moved — you mid-surgery, an agent that
committed — refuses to a person, leaves the item blocked, and says so. A checkout
the [convergence sweep](operations.md#recovering-interrupted-runs) retired
refuses here too, and for the same reason: there is nothing left to hand back.
That is what the sweep's tail is for — a recent stoppage still has its checkout,
and an old one is replanned or re-run instead, from its branch and from the
preserved-work ref the sweep recorded before it took the directory. And **the
change has to still be in it**: a worktree the harness would call its own and that
holds nothing passes the check above and fails this one, and a developer handed
the reviewer's findings and an empty directory delivers an empty repair or
reinvents the change from them. That last one is the one condition a stall in
its developer attempt is not held to, because that attempt may never have
written anything and an empty worktree is what it starts from — and the resumed
run makes the same exception, so the two cannot disagree about which
continuations may start on an empty worktree. A stall at the checks or the
review is held to it like any repair: its attempt was complete, and the change
that attempt left is the whole of what the step asked again has to judge.

The run asks that last question again itself, on every resume whose worktree is
supposed to hold a change already — one picked up inside its repair loop, and one
picked up at the checks or the review, which has a developer attempt behind it
and nothing else for those steps to judge. Only the run owed its first attempt is
exempt. And a **fresh run is refused where a repair is owed**: an item whose last
run stopped with its change preserved on a branch does not get started over from
nothing, because a clean worktree off the target branch looks perfectly valid and
is caught by nothing downstream. The refusal names the branch and both ways out,
and `yoyo triage rerun` is the one that starts a fresh run deliberately: it
carries the kept change forward into the fresh run, with any conflicts left for
its developer to resolve, falling back to the target branch only where that
change's branch is gone, and a claimed re-run is
exactly what lets a fresh run through.

The repair is also dispatched to the run it is about rather than to the item:
carrying it out re-enters that run or refuses, and creates no worktree either
way. That is what makes the refusal above a backstop rather than the only
defense — every recorded case of a repair round going missing was a dispatch
that started something fresh in its place.

`yoyo triage rearm <run-id> --reason "<what the development manager decided>"`
is the third, and it is about the other thing that stops: an approved change
published to a forge that queued its merge and then dropped it. **It repeats
exactly the request your reviewer's verdict authorized** — the same pull request,
by the method that verdict's own merge recorded, pinned to the commit that was
integrated — and it overrides nothing to do it. Administrator privileges are
never used, and repeating an identical request is not merging past a
requirement: the forge runs its whole requirement machinery again. It takes the
target branch's promotion lease before it asks the forge anything and holds it
across the check and the merge together, so it queues behind whatever is
promoting into that branch rather than racing it — and so nothing can move the
target between the check that authorizes the merge and the merge itself.

Five things refuse it, all of them asked before anything is spent. The forge's
own merge state has to name nothing only a person can satisfy — a conflict with
the base, a draft, a base branch that moved ahead, a protection rule the request
does not meet — and a merge state that could not be read refuses too. The request
has to be unchanged: its head is still the commit that was integrated, and the
remote target still passes the same pre-merge content check the original gate
ran. The run that made the publication has to be terminally recorded and the item
has to have no run in flight — a re-arm against live work is what stranded a
hand-written amendment on a preserved branch on 2026-08-19, when the forge merged
an earlier promotion mid-run and that run's republish then failed. And a decision
of the development manager's has to be there to carry out and not already carried
out — and still standing, since a later decision about the same run supersedes
it: **one re-arm per publication**, after which a further drop is an escalation
rather than another re-arm, and the blocker the sweep leaves for a second drop
says exactly that. Your hold on intake does not apply, because a re-arm chooses
no work — it repeats a merge an approving verdict already authorized, for a
change that already passed every gate, whether that change is already on the
local target or, on a target the forge protects, only on its pull request
([configuration](configuration.md#a-protected-target-lands-through-its-pull-request)).

**The same verb arms a request nothing ever asked the forge to merge.** Such a
publication — its record holds the pull request, with no merge queued, none
dropped, and no account of anything going wrong — is docketed the moment it is
recorded, and a `rearm` decision about it is carried out as the merge request
the run's own merge would have made: that merge's method, since no method was
ever recorded, pinned to the promoted commit, under every refusal above. It is
held to two more, read from the forge's checks under the promotion lease: the
request's head has to be level with its target, and no check on its head may be
failing. Each refusal names its gate, and a reading of the checks that could
not be made refuses too. A `rerun` decision is the other answer, and hands the
change back for a fresh run; once it is carried out the prior run's publication
is marked handed back and nothing names it as waiting any more. A request the
forge has closed unmerged is offered the re-run alone. A watching `yoyo work` session carries the re-arm
out itself on its next pull, and a refusal is written onto the item naming the
gate and comes back to you on the docket. A temporary refusal is asked again
only once it has cooled. A permanent refusal is delivered once as a new stoppage
and is not retried until you record a new decision. A re-arm of a run that never
promoted its change cannot be made, so it is recorded as a permanent refusal
naming the re-run or an escalation as the decision to record instead; a re-arm never
brings a head up to date, so a head behind or in conflict with its target is a
re-run too. `yoyo triage rearm` makes it now
rather than at the next pull. Before yoyodyne-ifd.429.31 nothing armed this
state, and its only exit was a hand merge on the forge.

The harness carries out none of the other three: a re-scope, a wait, and an
escalation ask for no action at all. A `stop` and a `retire-raise` are each
carried out as they are recorded rather than by a pass, and neither spends
anything. The budget is spent when the decision is
recorded whether or not the harness acts on it, which is the same direction
every counter here fails in: an attempt nobody took rather than one nobody
counted. What triage changed is that stopped work is decided by the role that
owns it, the decision is durable on the item, and it reaches you only when the
development manager judged it had to.

### Deciding the brake's hold on intake

Two decisions of hers are about no run at all: this one, and which of two
machines' versions of an item stands, described next. When the failure-storm brake holds
intake — that many runs blocked in a row, with nothing landing between them —
the poll that trips it summons her sweep out of its cadence with the runs that
blocked and the reason each blocked in the message that wakes her, and what it
asks first is what happens to the hold. She records that as a `brake` action,
which names no item and takes one of three decisions: `release`, because the
stops were verdicts on three changes rather than on the machine, and the
watching session lifts the hold at its next poll; `probe`, to keep the hold and
have the session start one probe run now, which reopens intake if it lands and
keeps it held — and summons her again, with the probe's own stoppage — if it
blocks; or `escalate`, to keep the hold and hand it to the Lead Product
Manager, who decides whether intake reopens, which she makes with a report at
`warning` severity so it reaches her. You are told and may release it, and it
never waits on you: the brake summons the development manager, never you. The
other way it is escalated is the harness's: the summons names which cycle of
the loop it is and at what cycle the harness stops asking, and at
`execution.brake_escalation_cycles` blocked probes with no escalation of hers
the harness escalates the hold to the Lead Product Manager itself, after which
a `probe` decision is refused and a `release` still lifts it. The decision lands on the hold's own
record, naming her conversation and turn, and it lifts and starts nothing from
the conversation: the watching session reads it at its next poll and acts. A
`brake` decision aimed at a hold you placed is refused, because that switch is
yours. The runs themselves are triaged as above, entry by entry, and neither
kind of decision decides the other. Where she records no brake decision by
`execution.brake_cooldown`, the session probes by itself; the whole of that is
in [operations](operations.md#pausing-everything-and-resuming-it).


### Deciding which of two machines' versions stands

With team mode on, each forge check merges the tracker's export from the shared
branch into this machine's tracker. Where two machines changed one item in ways
that cannot be merged, the harness changes neither version, holds the item so
nothing it chooses starts it, and puts a report on the development manager's
list naming both versions ([the tracker between
machines](operations.md#the-tracker-between-machines)). She settles it with a
`keep_version` action naming the item and one of two decisions: `here`, to keep
this machine's version, or `shared`, to keep the version in the shared export.
The decision is recorded on the hold, naming her conversation and turn, and the
conversation changes nothing else: the next forge check carries it out and ends
the hold. Where the shared export removed the item, `shared` is refused, because
the harness cannot remove an item from the tracker, and the hold stands; she keeps
`here`, and asks the Lead Product Manager to retire the item if it should not go
on. With team mode off, `keep_version` is refused, because no check would carry it
out.
### Resuming an approved change the environment stopped

`yoyo triage resume <run-id>` is the one action here that carries out no
decision, because the stoppage it answers asks for none. A change the reviewer
approved can still stop short of the target branch for reasons that are not
about the change: the primary checkout carrying an edit you had not committed,
a tracker read that timed out under load, a forge or a network that went away.
Each of those ends the run, and each used to reach the development manager as
a stoppage to decide about — where every decision she could record spent
something for it. A repair was refused outright, because the run recorded no
findings, failing check, or refused paths to hand back; a re-run spent the
item's re-run budget and bought a fresh run and a fresh review of a change
nobody disputed. Five overrides were signed on yoyodyne-ifd.309 that way, four
of them for the environment.

So the harness records such a stop for what it is. As the run ends it reads
the error that ended it — a dirty checkout by the worktree manager's sentinel,
a transport that did not answer by the same closed reading of the error's
text the [recovery rule](operations.md#waiting-out-a-network-that-dropped)
waits out elsewhere — and where the change was approved and nothing was
promoted, it writes an *integration stop* on the run: the cause and the step.
It reads the step's own failure and not the whole error: a run that stopped
and then could not record the stop ends on both, and a blocker write that
timed out reads as transport whatever it was recording, which is how
yoyodyne-ifd.441's replay conflict was once recorded as weather. The docket entry carries
it too, names the harness as the next mover, and prints the command — in one
sentence saying the change is approved, what stopped it, and that `yoyo triage
resume` is what it needs. The channel line for the stop ends on that same
sentence, and so does the refusal `yoyo triage repair` gives if it is asked for
such a run instead. The entry says so while the run's branch is there, which
it asks the repository each time the docket is built, by the look and the rule
the pull's hold and `yoyo status` ask too — and the channel line and the
repair's refusal ask it the same way, the line as it is said and the refusal as
it is given. A stop whose branch is gone is one the resume would refuse, so
none of them names the resume: the channel line and the refusal each say the
branch is gone, what was found of the worktree, and that a re-run is the way
on because the approved change has nothing left for a resume to promote. The
entry says the same, and it
names the development manager as the next mover — or the harness, where a
decision of hers about the stoppage is recorded and not yet carried out. Where
the worktree is gone as well and nothing is decided, the pull's hold lets the
item go, so the entry names the next pull instead: that is what starts the item
over, and nothing about it waits on her unless she wants it held back. The
resume then makes the run live again at exactly that step, with the approval
it already has, and the pipeline promotes — replay onto where the target now
stands, push, merge request — without invoking anybody: no developer attempt,
no review round, no repair grant, no re-run, and every counter on the item's
triage record where the review left it. The resumption is recorded on the run
as a continuation rather than an attempt, `/status` says **approved, resuming
integration** of the run while it promotes, and the item's notes carry the
harness's own account of the stop it superseded, plus whatever `--reason` you
gave beside it, attributed to the command rather than to any role.

Five things refuse it, all asked before anything is written, so a refused
resume leaves the run exactly as it stopped and asking again once the cause
has cleared resumes the same run. The run's own record has to say it is one
of these — an approving verdict standing, no promotion, an integration stop
recorded, the branch still there, fewer than sixteen resumptions already on it
— and a run whose record says anything else is refused naming what it is and
which verb it needs. The sixteen is the record's own bound rather than a cap on
the item: nothing spends toward it, and a promotion the environment has
stopped that often needs somebody looking at the machine, after which a re-run
is the way on. The primary checkout has
to be one a promotion can be made from again, because it is what stopped the
run once already. The item must not be closed or waiting on other work. And
the preserved worktree has to be as the harness left it and still hold the
approved change, on the same two conditions a repair asks and to the same
person — two refusals, asked last. Two more things are waits rather than
refusals, and write nothing: your hold on intake applies, for the reason it
applies to a repair, and a full harness waits for a slot.

Two causes are resumed by the harness itself, with nobody typing the command.
The first is the tracker, GitHub, or the network not answering — a reset
connection, a tracker call killed at its time limit, a forge that went away. A dropped
connection is waited out under the operating rules, and an approved change it
stopped is waited out the same way. At each pull the harness's own pass over
stopped work tries the same resume: it lists the target on the remote and reads
the item from the tracker before it writes anything, and while either still
does not answer it writes onto the run what it is waiting for and when it last
tried, and tries again at the next pull. Once both answer it resumes the run
exactly as the command would, charging nothing, and the change lands. The
second is an approved change the merge queue let go without landing it, for
something that says nothing about the change: the same pass resumes the run from
its kept commit in the next free developer slot, ahead of fresh work, and the
commit is admitted to the queue again. For both, `yoyo
status`, the docket entry, the hold the pull reads, the factory health check,
and the item's notes all say the harness resumes it by itself and name no
command; `yoyo status` and the health check add what the last try was waiting
for and when. A try that meets anything else — a worktree that is not as the
harness left it, an item closed meanwhile — stops the harness trying: it writes
why onto the run and the item, and the stop is then the development manager's
like any other, with `yoyo triage resume` still the way to finish it once that
is settled. A decision she records about such a stop is carried out instead of
the harness's own try. Every other cause is resumed only when asked, as above.

A worktree the [convergence sweep](operations.md#recovering-interrupted-runs)
retired while the run stood stopped is neither. The branch still holds the
reviewed commit, so the resume puts the checkout back from the branch at
exactly that commit — after the waits, because it is the one write made before
the re-entry — and records on the run that the checkout is back as it does so,
so a refusal past it leaves a stopped run whose worktree is there again rather
than a record that says it is gone. A branch that has moved past the recorded
commit, or a sweep that captured uncommitted work off the directory, refuses
to a person: what a restored checkout would promote is not what was reviewed.

One thing leaves the resumed path, and it leaves it exactly as it always did:
a replay onto a target that moved re-earns the checks and the review like any
replay, and a replay that conflicts goes back to the change's developer as a
repair attempt, or stops the run for a person with both sides preserved where no
attempt is left. A conflict is never recorded as an integration stop, because the
environment does not answer for it; it is recorded on the run as a *replay
conflict* instead, written before the blocker about it is attempted on the
tracker so it survives that write failing, and the record refuses the two
together. The docket entry for such a run names the conflict and you as the
next mover, names `yoyo triage repair` as the verb that hands the conflict back
to the run's current developer session (yoyodyne-ifd.132), and says the resume is not the
answer; asked anyway, the resume refuses in the same sentence.

Everything you type as a command — `/status`, `/backlog`, `/show`, `/work`,
`/reports`, `/refresh` — means the same thing in every conversation, because
those are your authority carried out by the harness rather than anything the
agent did.

## The same conversation from Slack

`yoyo chat` is not the only way into it. Where the
[Slack sink](slack/setup.md#asking-the-app-directly) is running, @-mentioning the
app in its channel reaches the same Lead Product Manager, and the answer comes back in
the thread you asked in and in the Lead Product Manager's own name.

It is the same conversation and not a copy of one. There is one durable record
per agent, and the terminal and the channel are two clients of it: the provider
session is resumed rather than restarted, the turns accumulate on one record, and
a proposal put to you in one client is decided in the other — `y` typed in the
channel approves what `yoyo chat` offered you, because the harness carries out a
decision the same way whichever client it arrived through. So a question you
asked before you left your desk is answered from a phone, and what was said there
is in front of you when you open `yoyo chat` again.

What is exclusive is a turn, [as it is everywhere](#talking-to-the-other-agents),
and that is what the two rules around it are for. The channel takes the
conversation when you say something and gives it back as soon as the answer is
in hand — the same span your own window holds it for, so neither client is ever
locked out for longer than one turn, and a `yoyo chat` waiting at its prompt
holds nothing against the channel at all. Where another turn holds the
conversation when your message arrives — the channel answering something else,
your terminal answering, or the harness delivering something to it — the message
is queued rather than refused, and the thread says so. It is passed on as soon
as that turn ends, in the order such messages arrived, even if the Slack app
restarts in between; the thread is told when it has been, and the answer follows
there as usual. And the channel's wait is bounded, at ten minutes unless the
Lead Product Manager's `time_limits.slack_turn` says otherwise, after which the
thread is told what happened: the wait running out, or the provider's own
reason, which for an exhausted usage limit is that limit in its own words. A turn that steers work
can wait on capacity for hours, and that is a thing you choose at a terminal
rather than something a channel does to you while you watch a thread.

That bound is on your wait rather than on the turn: a turn the channel stopped
waiting for may still be running. A turn sleeping out a provider usage window
releases the conversation while it waits, and takes it back before asking again;
other messages can reach the Lead Product Manager during that wait. While a
provider is actively answering, the turn holds the conversation and a new channel
message is answered with the Lead Product Manager being busy. `yoyo chat` is not refused, and it does not show you a turn
that is still being written: it queues behind that turn, says that another
process is mid-turn and that it is waiting, and then continues the same
conversation from wherever the turn got to. `yoyo agent list` says whether the
Lead Product Manager is still mid-turn without waiting on it, which is the reading to
take before deciding whether to wait.

Two things do not go to the Lead Product Manager from there. Where things stand is
answered without a turn: `@yoyodyne status` is the read model's own four lines
rather than something the Lead Product Manager was asked for. And the commands above
are refused with where to type them: they are your authority carried out by the
harness, so `@yoyodyne /backlog` is answered rather than read out to the Lead Product
Manager as a sentence, and costs nothing. Talking to it at all is held to the
same `direct-work` grant a thread reply is, because it admits work, reorders the
queue, and spends your money.

## What the conversation looks like on a terminal

On a terminal, the line you are composing has a region of its own at the bottom
of the screen and everything the harness writes goes above it. A reply, a
proposal, or a run that finishes never lands in the middle of a half-typed
sentence: what you have typed stays exactly as it is, and you carry on from
where you were. The conversation is written into the terminal's ordinary output
rather than an alternate screen, so scrollback, selection and copying, and
resizing keep working on it as they would on any other command's output. Editing
what you are composing uses the keys a shell's own line editor does:

- the arrow keys, home and end, and Ctrl-A and Ctrl-E for the start and end;
- Option or Alt held with the left and right arrows, or Alt-B and Alt-F, to move
  a word at a time;
- backspace and delete, and backspace with Option or Alt held, or Ctrl-W, to
  delete the word before the cursor;
- Ctrl-U to delete everything before the cursor, and Ctrl-K everything after it
  to the end of its line, or the newline at the end of one;
- Ctrl-Y to put back what those last deleted. Several deletions in a row are put
  back together, and what you deleted from one message can be put into the next.

Any other key is ignored rather than typed into the message. Tab is ignored too,
except while the list of commands a slash opens is showing, where it completes
the marked name (see the commands above).

Up and down move between the lines of a message of more than one line. On its
first line, up brings back the message you sent before it, and each further
press goes one message further back; down comes forward again, and past the last
message you sent brings back what you were writing, exactly as you left it. A
message brought back this way is edited and sent like any other, and a change
you make to one and then move away from is not kept. What up brings back is what
you typed at the prompt in this conversation, including in an earlier `yoyo
chat` you have since left: those messages are read back from the conversation's
own record when it opens. A command such as `/backlog` is brought back too for as
long as the conversation stays open, but is not recorded, so it is not there once
you open it again; and neither is anything said to the role some other way, by a
scheduled pass, by Slack, or with `yoyo chat -m`. A conversation started with
`--new` starts with nothing to bring back.

Return sends the message, and shift-return puts a newline in it, so what you say
can be more than one line. Whether shift-return reaches yoyo at all is the
terminal's decision rather than yoyo's: in a terminal's legacy mode return and
shift-return are the same byte, and a key that silently does nothing is worse
than one you were never offered. So the terminal is asked when the conversation
opens — the kitty keyboard protocol, or xterm's modifyOtherKeys — and where it
answers, shift-return inserts a newline. Where it does not, **alt-return** does,
and so does **ending a line with a backslash**, which asks the terminal for
nothing at all and works on a redirected stream too. `/help` says which of these
this terminal supports rather than listing all of them at you. Where shift-return
is not reported, `/help` also names `/terminal-setup`, which sets the terminal
itself up so that shift-return sends what alt-return sends — escape, then
return — and so adds a new line whatever the terminal will report. It says which
terminal it found and what it is about to change before changing it. In iTerm2
it adds shift-return to the global key bindings (Settings, then Keys, then Key
Bindings), and iTerm2 has to be quit and opened again to use it; in VS Code
(and VS Code Insiders) it adds a keybinding to the editor's `keybindings.json`
that applies only while the terminal has the focus, and VS Code reads it at once.
Running it again changes nothing more, and a binding you already put on
shift-return is left alone. Terminal.app cannot be told what to send for
shift-return, so there, as on any terminal it does not know, it names the
terminal and the keys that work instead; in Terminal.app alt-return is option
and return once Use Option as Meta key is ticked under Settings, Profiles,
Keyboard. A terminal that already reports shift-return is told there is nothing
to change. The price of the
backslash is that a message ending in one cannot be typed: the backslash is what
carries the line on. What you compose is drawn in the same region, over as many
rows as it has lines, and reaches the Lead Product Manager with its lines where you
put them. A message with more lines than your window has rows is drawn as the
part of it that fits — the end of it, where you are typing, or wherever you have
moved the cursor to — because a region drawn past the top of the window could no
longer be erased without taking the conversation above it. Only the drawing is
bounded: the message you send is all of it.

A paste is one message, newlines and all. The terminal is asked to bracket what
is pasted — the `ESC[200~ … ESC[201~` that kitty, xterm, and Terminal.app all
wrap a paste in — so a block of several lines, blank lines among them, lands in
the region as one message with its lines where they were, and return then sends
it; before this a paste of three lines sent the first and spilled the other two
into the prompts that followed. There is no question a terminal answers about
the mode, so it is asked for on every terminal rather than negotiated the way
shift-return is, and one without the mode goes on handing a paste over as
keystrokes, which is what every terminal did before. Only the newlines are kept exactly as they were: a tab in a paste
becomes a space, because the region measures what it drew in columns and a tab
is as wide as the terminal decides, and any other control character is dropped
as it is when typed. The bracketing is turned off whenever the terminal changes
hands, exactly as the keyboard is.

A long paste is shown in the prompt as one line naming it, such as
`[Pasted text #1 +42 lines]`, rather than drawn in full; one that is a single
line of more than a thousand characters is named by its characters instead. A
paste of three lines or fewer is shown as it is. You can type before and after
the label, the cursor steps over it as one character, backspace removes it
whole, and Ctrl-U or Ctrl-W cut it like anything else, for Ctrl-Y to put back.
Two pastes in one message are numbered in the order they were pasted. Only the
drawing is shortened: the message sent, the one recorded in the conversation,
and the one written above the prompt once it is sent all carry the whole of
what was pasted, where the label stood.

Esc and Ctrl-C work as they do in Claude Code. While a turn is being answered,
Esc stops it and puts you back at the prompt with the conversation intact; the
conversation's record says you stopped it, nothing the Lead Product Manager
asked for after that is carried out, and anything it had already done is
reported as usual. Ctrl-C stops a turn the same way, except that where you
have started typing beside the turn it clears that first, as it does at any
prompt, and a second press stops the turn. At the prompt, Ctrl-C
clears what you are typing — Ctrl-Y puts it back — and on an empty prompt it
says that pressing it again ends the conversation; a second press within two
seconds does. Anything else you type while a turn is being answered goes into
the line under it, described below. Esc on its own is told apart from the keys whose
sequences begin with the same byte by waiting a tenth of a second for anything
to follow it, so over a very slow connection an arrow key can occasionally
arrive as Esc. Ctrl-C is read as a key only while yoyo is reading the keyboard
— at the prompt and while a turn is being answered — and the rest of the time it
interrupts as it always did, so a wait for another process to finish its turn
still ends on it.

What the harness prints after an answer — the tracker actions it carried out,
what it read, what the role reported — is shown shortened on a terminal, as
Claude Code shows a tool's output. A block of more than eight lines is shown as
its first five and a line such as `… 23 more lines; press Ctrl-O to show them
in full`. Ctrl-O, at the prompt or while a turn is being answered, writes every
block shortened after the last answer in full, and leaves what you are typing as
it was. The answer itself is never shortened, nor is the account of work
admitted to the queue without asking you, and a conversation held over a stream
that is not a terminal is printed in full as it always was.

Ctrl-Z still stops the conversation. A terminal that has agreed to report
shift-return stops raising the signal keys itself, so yoyo raises what it
reports — to the same process group the terminal would have. The keyboard is handed back exactly as it was
found whenever the terminal changes hands: when the conversation ends, and when
Ctrl-Z stops it, so the shell you drop into finds none of this on it. Resuming
takes it back and asks again, because what a terminal agreed to before a stop is
not what it is doing after one.

While a turn is being answered, the line below the conversation says what it is
doing: a spinner, the phase it has reached, and how long you have been waiting.
The phases are read off the same event stream the turn is already recording —
your message going out, the model thinking, the model writing its reply, the
harness carrying out tracker actions it asked for — and a provider that is
refusing requests is named as exactly that, with the attempt it is on, because a
turn that is slow because the service or your account is declining work is
telling you something worth knowing. Nothing arriving for twenty seconds stops
the animation: the line then says how long it has been quiet, because a display
that keeps moving through a stall looks like progress, and looking like progress
is worse than saying nothing. It ends by naming the key that stops the turn,
`esc to stop`. It is drawn above the line you are typing and erased when there
is a reply to read, so it is never in your way and never in the scrollback.

The line you type in stays open under it the whole time, so you can write your
next message while the answer is still arriving. Return sends it, but not yet:
it is shown under the account of the turn as `waiting to send:` and goes as your
next message the moment the answer has arrived, after anything you are asked to
decide about that answer. Until then it is still yours. Up on an empty line takes
the last waiting message back into the line, where you can change it and send it
again, or empty it, which withdraws it. Several can wait at once and go in the
order you sent them, each as its own message. A message still waiting when the
conversation ends is left on screen marked `not sent:`. Stopping the turn with
Esc leaves what is waiting as it was, so it goes once the stop has been said. A
command typed while a
turn is being answered runs at once and answers above the line: `/hold` holds
intake, `/stop` stops the run, `/directive` is in force, and `/status` reads the
harness, there and then. What a command writes into this conversation's own log
— the entry saying it was done, and the note the Lead Product Manager is told on
its next turn — is written the moment the answer has arrived, because the turn
numbers the log's entries as they arrive and an entry slipped in beside it would
take a number the turn is about to use. Four commands wait with the messages
instead, and say so when you send them: `/refresh`, because it replaces the
picture the answer is being written from; `/wait`, because it would stop you
typing until the run finished; and `/exit` and `/quit`, which end the
conversation once the answer has arrived. This is a terminal's: a
conversation held over a stream reads your next line once the answer is written,
as it always has.

The reply itself arrives while it is being written rather than all at once when
it is finished. The provider reports the Lead Product Manager's message before the
terminal result the turn is recorded from, so the text already exists before the
turn is over and what changed is only when you are shown it. It reads exactly as
the finished reply reads — the same opening, the same Markdown, the same
questions in the same colour — and it is not written a second time when the turn
ends. The blocks the Lead Product Manager writes for the harness rather than for you
are not shown as prose: a proposal, a tracker action, a concern, and a report
are each reported in their own way once the turn is over, and the source of one
arriving mid-sentence would be the protocol rather than the answer. None of this
touches the record: the reply that is recorded, the events, and
`--message --json` are byte for byte what they would have been with nobody
watching, because the fragments are the same text the harness had already
redacted and already written down. A turn whose provider stops before the reply
is finished says so on the line after the prose it managed to show, because
prose that simply stops reads as a Lead Product Manager that had nothing more to say.

Between turns that line carries what the conversation has cost: what the last
answer was charged and what this session has spent, taken from what the provider
itself reported per invocation and worked out no further. It is replaced rather
than written into the conversation, so a running total is somewhere you can see
it rather than a log of itself, and a provider that reports no cost is left
unanswered rather than reported as free. Work in progress covers it while there
is any, because what you are waiting on is the more urgent of the two.

A horizontal rule separates your turn from the answer to it, and colour tells
apart the things you have to act on rather than read past: a question the
Lead Product Manager asks you is orange, and a proposal awaiting your decision and
the harness's own answer to a command each have a colour of their own. A
proposal is framed as a card so a batch of them reads as several things rather
than one wall of text; the frame is decoration exactly as the rule is, and where
decoration is suppressed the same card is its heading with the body indented
under it. The states work is in are coloured too, and the same way wherever they
appear — running blue, blocked orange, done green, failed red — so `/status` is
read down its aligned columns rather than picked out of ragged prose. So is what
a report or a concern is asking for: something already wrong is red and bold,
a risk that has not cost anything yet is orange, and a note is left plain,
because a listing where every line is coloured has no emphasis left for the line
that matters. That one carries a mark as well as a colour — `!!` at the left
margin for critical and `!` for warning, in the column before the identifier —
so the pile can be scanned down its margin, and so the distinction is the one
thing here that survives a terminal which cannot be dressed at all. A concern is
marked the same way, by kind: work the Lead Product Manager says would cut against a
goal is the critical one, and the two that are questions about incomplete goals
or about its own judgement are warnings. Colour is
an addition to the text and never what carries the meaning — the question still
ends in a question mark, the proposal still says what it is proposing, the group
still says "blocked (2)" in words — so a transcript with the escapes stripped
out loses the decoration and nothing else. `NO_COLOR`, a terminal that reports
itself as `dumb`, and output that is not a terminal each suppress all of it
together — the colour, the rules, the cards, the reply shown as it forms, the
milestones a run reports, the bell and window title, and the cost line — because
every one of them writes an escape or depends on there being a moment at which
something unprompted can be written, and somebody who asked for an undecorated
conversation asked for all of it.

The Lead Product Manager writes Markdown, and on a terminal you read it as Markdown:
headings, list markers, thematic breaks, and bold spans are shown as structure
rather than spelled out in punctuation. That is presentation and only
presentation. Nothing is added to the reply and nothing is taken out of it —
every escape is inserted between characters that were already there — so the
same reply stripped of its escapes is the recorded reply byte for byte, and a
stream that may not be dressed is shown exactly what was written.

Anywhere else the same conversation is an ordinary stream of text. A pipe, a
file, a redirected terminal, and a terminal that reports itself as `dumb` get no
cursor control, no colour, and no rules at all: the same lines in the same order
a redirected conversation has always had, plus each phase of a turn said once as
a line of its own, with nothing in it that a clock decided — there is nothing to
animate or erase on a stream, and a transcript whose contents depended on how
long the provider took would not be one you could compare against another. For
the same reason a stream is shown the reply when it is finished rather than as
it forms, and a run it started is not watched at all: a stream has no moment
where you are waiting with the screen to yourself, so anything written between
two lines that are already buffered would make what the transcript holds depend
on timing. None of this reaches the recorded reply, the event stream, or
`--json` — it is how the conversation is shown and nothing more, so what is
recorded is identical either way.

## How fresh the conversation's picture is, and how to refresh it

The specifications and tracker the Lead Product Manager reads are gathered once, when
a conversation opens, and sent on its first turn only. Every later turn resumes a
provider session that already holds them, so re-sending would pay to restate what
it was already told. The consequence is worth knowing before it surprises you:
**a resumed conversation keeps the snapshot it opened with.** Change a
specification, and a conversation started beforehand will still describe the old
one, confidently, because that is genuinely the evidence it has.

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
the session again. The development manager's conversation showed where that
ends: about twenty re-reads of roughly a megabyte each went into one session
from 2026-09-20, and on 2026-09-23 a turn that failed was asked again with the
whole picture some twenty-five times, until the session passed the 32 MB the
provider accepts in one request and no turn could be taken at all. So the text
of the last delivered picture is kept beside the record, and a refresh is
delivered as the sections that differ from it: the changed lines of a document
or listing both pictures carry, with a line or two around them to show where
they sit, a section that is new in full, and a section that is gone by name.
Every section not named is as the agent was last given it, and the framing tells
it so. The turn after a refresh is as large as what moved rather than as large
as the product. A conversation that has nothing to compare against — one begun
before the text was kept — gets the whole picture once, and changes after that;
and a turn rebuilt for a provider holding no session is given the whole picture
in front of the changes, since changes mean nothing to a provider that never
held what they changed.

**A session is compacted before it outgrows the request.** Smaller turns slow a
session's growth without bounding it, and the provider's own compaction triggers
on its token count rather than on the request ceiling — and sends the whole
session to do it, so on 2026-09-24 a Lead Product Manager session at about 34 MB
could not even be compacted. So the harness measures each provider session
itself, as the bytes of every prompt it sent the session, every reply it got
back, and every result the session's own tool calls returned, and records the measure on the conversation beside the budget it is held
to (`provider_session_bytes` and `provider_session_budget_bytes`, and
`session_bytes` and `session_budget_bytes` in `--json` evidence). The budget is
8 MiB, a quarter of the 32 MB ceiling, because the provider's request carries
framing, encoding, and reasoning the harness never sees. Before a turn that would
take the session past it, a role that keeps memory receives the save turn
[described above](#what-the-management-roles-remember), on the old session.
After its memory writes are attempted, the waiting turn is sent without the
session: the conversation is rebuilt
from its record in front of the turn, exactly as for a provider holding no
session, and the provider's answer starts a new session the measure starts again
from. That is recorded as a `session.compacted` event naming the old session,
its size, and the budget. A rebuild that cannot be made is recorded as
`session.compaction_failed` and the turn is not sent, and the error says so;
it is not a provider refusal, so nothing waits and asks again. A session recorded
before the harness measured sessions is compacted on its next turn, since
nobody knows how large it is.

**The rebuilt request must fit the endpoint too.** A small new session can still
start with too large a prompt: the working picture, recent exchange, memories,
role instructions and current evidence all travel together. Before sending,
the harness asks the selected adapter to measure what it will send, including
its own added instructions, and reserves five percent of that endpoint's bound.
Codex accepts at most 1,048,576 characters of input; the adapter counts UTF-8
bytes conservatively. Claude Code's supplied text is measured with JSON
escaping against the API's 32 MiB ceiling; its hidden native history still needs
the session budget above.

When a reconstruction is over the bound, the harness lowers the existing
rebuild's allowance for old messages until the request fits, oldest first. The
role is told how many messages are omitted and where they remain. Its current
turn, role instructions, saved memories and pending results are kept intact.
Decisions and docket entries stay in their durable stores;
shortening a request removes no stored record. The event log records the
shortening as `session.compacted` with reason `request_size`. The check runs
after endpoint selection, so failover uses the receiving endpoint's bound.
If a provider still rejects input for size, including Codex's `input_too_large`,
the harness tries the turn once with a shorter reconstruction and records
`request_size_retry`; a served retry completes the same pass. This also applies
to the memory-save turn before compaction. Capacity waits keep the shortened
request and do not renew its size retry. If another turn advances the record
while it waits, the harness rebuilds from that newer record with the reduced
history allowance. A second size refusal ends that turn.
A reconstruction that cannot read the durable record ends without another
provider attempt, returns the read error, and retains the event position of
any session replacement already recorded.

**The briefing is fitted to the endpoint as well.** The product briefing may
be up to 2.5 MiB, which is more than Codex accepts, and a first turn has no
old messages to drop. So once no old messages are left to drop, the briefing's
own sections give way, in this order: the shipped documentation, the command
help, decision records, designs, architectural invariants, directory indexes,
and last the specifications. Within each kind the longest goes first. A section
that only has to lose part of itself keeps its opening; one that would keep
less than 4 KiB is left out whole. Each keeps its heading with a note saying
what became of it, and the briefing ends with a list of what gave way, with
each document's path and how to read it with a repository read. The role's
instructions, a specification carrying the standing goals, the section saying
whether a brief and goals are recorded, the work items and docket, memories,
pending results and the operator's message never give way. The `session.compacted` event records the
briefing's size before and after and each section that gave way. If even the
parts that never give way are over the bound, the turn is refused once, before
the provider is started, with an error naming the size of the role's
instructions, of the shortest briefing, and of the turn's own evidence; nothing
is retried.

A memory write that would exceed the 131,072-byte live memory budget is refused
whole, including a memory compaction: it changes no memory. The refusal names
the proposed total, the current total, the budget, and the three largest current
memories by name and size, so the role can shorten or retire one. A write that
would take the list of memories past 12 KiB, or the memories marked for every
turn past 4 KiB, is refused the same way, naming the size and the bound. A budget
refusal during the save turn does not stop the session rebuild or the waiting
reply. The role receives the refused write's result on its next turn, including
the turn answering the waiting message after the rebuild, and with it the whole
text of the refused note.

**A recurring turn starts a provider session of its own.** Everything above
is about a turn the operator opens, which resumes the conversation's session
and is unchanged. A turn a [recurring task](configuration.md#recurring-tasks)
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
mid-turn, the next process to open the conversation puts it back. The picture
the recurring turn carried went to its own session, so a refresh it carried is
still given to your next turn.

**The briefing a recurring turn starts from carries the product intent whole
and leaves the other documents out.** The role's own designs, decision records
and architectural invariants, the shipped documentation and the command help
are each replaced by their heading and a note. The briefing ends with a list
of them under `Left out of what a recurring turn starts from`, with each path,
for the role to read with a repository read when the turn needs one. The
product intent, the directory indexes, the section saying whether a brief and
goals are recorded, and the work items and docket are carried whole.

**The part of the briefing that does not change is sent with the role's
instructions.** A provider reuses what it cached of an earlier request only up
to the end of a whole block, and the instructions are one block and the message
another. So the briefing's opening — its header, the section saying whether a
brief and goals are recorded, and the product intent with the directory
indexes — is sent at the end of the instructions block, after a short note
saying it is evidence and not instructions. It carries no time, count or
listing that moves when work lands, so two passes given the same instructions
and the same product intent send that block byte for byte the same, and the
second pass's new session reads it from the cache the first one wrote. The
rest of the briefing — the documents left out with their sizes, what the
product ships, the work items, the docket and the list of what was left out —
opens the message, ahead of the memories. On Claude Code, which sends the
instructions apart from the message and does not keep them in the session,
every round of the pass sends the same instructions block, so nothing the pass
started from is lost from its session. Codex puts the instructions inside the
message, so its session keeps them: a later round resuming the pass's session
there is sent the role's instructions without the briefing's first part, which
the session already holds, rather than adding the product intent to it once a
round. On Claude Code the management roles' invocations keep what they write
into the provider's cache for an hour (`CLAUDE_CODE_PROMPT_CACHE_TTL=1h`),
because a role's passes come about 45 minutes apart and a five-minute cache
would expire first. A change to the product intent or to a role's instructions
makes the next pass write the block again, once.

**The rest of the briefing is cached as a block of its own.** The work items,
the docket and the other sections of the briefing's second part are the same
from one pass to the next far more often than the memories, the previous
turn's account and the turn's message that follow them, which change every
pass. While the message was one block, the provider wrote all of it into the
cache afresh every pass, the unchanged work items with it. So on Claude Code
the first round of a pass sends its message as two blocks of one message: the
briefing's second part, marked for the provider to cache with the same
lifetime as the instructions, and then everything after it. The next pass's
new session reads the second part from the cache whenever it is byte for byte
the same, and only what follows is written fresh. Claude Code passes that
marker through, keeps it when the pass's session is resumed, and stays within
the provider's limit of four markers. A later round of the pass, which resumes
the session, sends only its own message, and a briefing shortened to fit a
request is not marked. Codex has no way to mark a block, so it is sent the
message as before.

Nothing may change ahead of that block either. Claude Code takes a snapshot of
the working directory's git status — its branch, its changed files and its
latest commits — and, for a role whose per-machine sections are kept out of the
cached instructions, sends it as the first user message, in front of the
briefing. The management roles run in the project's own checkout, whose main
branch moves every time a change lands, so the snapshot differed between almost
every two passes and the next pass read only the instructions from the cache:
over the morning the block went live, every pass with an unchanged briefing read
it back when the checkout had not moved since the role's previous pass and wrote
it again when it had. So a management role's invocations are made with that
snapshot turned off (`CLAUDE_CODE_DISABLE_GIT_INSTRUCTIONS`). The role has no
tools and reads the repository only through the harness, so it loses nothing it
acts on. What Claude Code still sends there, such as the working directory and
the platform, stays the same from one pass to the next.

**What a recurring turn starts from is bounded.** The bound is a third of the
serving provider's context window, at about four bytes a token, measured the
way the adapter measures a request. That is 1,333,333 bytes on Claude Code's
opus and sonnet (a 1,000,000-token window) and 266,666 bytes on other Claude
models (200,000 tokens). On Codex it is 344,000 bytes (258,000 tokens). A
provider whose adapter states no window gets 200,000 tokens. The other two
thirds are left for the turn's own work, so the provider should not need to
compact the session. Nothing in the start gives way to the bound: not the
role's instructions, its memories, the product intent, the previous turn's
account, or the turn's message. A start over it is refused before the provider
is asked. The error names the size of each part, and the pass is recorded as a
firing that failed before its first turn. Each recurring turn writes a
`session.pass_started` event with its size, the bound, the window it came from,
the documents left out, how much of the briefing went with the instructions
(`unchanging_bytes`), how much of the message's opening was marked for the
cache (`message_cached_bytes`), and each part of what it started from in the order it was
sent, with its size and a digest (`parts`): the instructions, each section of
the briefing's two parts, and then the memories, previous account and message
together. The conversation record keeps the last pass's parts
(`pass_start_parts`), and the next pass names the first part that differs from
them (`first_changed_part`), or says nothing did (`same_as_previous`). Where
that part is the instructions or the briefing's first part, the pass wrote the
instructions block into the cache again rather than reading it; where it is in
the briefing's second part, the pass read the instructions block and wrote the
message from that section on; and where it is the memories, previous account
and message, the pass read the whole briefing from the cache. So this is where
to look when a pass's cache reads are lower than expected.

**What one recurring turn said reaches the next.** The role's memory holds its
judgment, and the previous turn's account holds what it did and what it said it
would do next. The harness keeps that account on the conversation record
(`pass_carried_forward`, at most 24 KiB, keeping the end of a longer one) and
gives it to the next recurring turn. It is also given once to the next turn
you open, since the session that turn resumes never saw it.

**A compaction the provider makes anyway is recorded.** Claude Code reports a
compaction with the session's size before it. Codex reports one only where its
stream says so, with no sizes. Each compaction is written to the
conversation's log as `session.provider_compacted`, with when it happened, why
where the provider said, and the sizes before and after where it gave them. It
is also on the pass's record and in [`yoyo sweeps`](operations.md#reading-what-the-recurring-tasks-found).
A recurring turn the provider compacts twice ends its pass as partial.

**The harness refreshes on its own past a threshold.** The line above turned
out not to be enough: on 2026-09-18 the Lead Product Manager advised adding a
section to CLAUDE.md that the file at HEAD had opened with for a month, from a
picture roughly 500 landings old, and the freshness line had said so every time
the conversation resumed. A line you have to act on is a line somebody
eventually reads past. So before every reply — every one, the first included —
the harness measures how far the picture has fallen behind the target branch,
in landings rather than hours, and writes the answer to the conversation's log
as a `context.measured` event: when the picture was gathered, against which
commit, how many landings and tracker changes since, the threshold, and what
was done about it. Past the threshold — `conversation.refresh_after_landings`,
20 unless [you set it](configuration.md#how-far-behind-a-conversations-picture-may-fall)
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

That is the amplifier of 2026-09-20. Every management turn was being refused
that day by the turn-size backstop, and each refusal came after a completed
re-read that went down with the process holding it, so one stuck picture became
21 full re-reads of the repository and the tracker — all of them discarded, all
of them measured from the same month-old commit. The backstop was corrected the
next day, which removed that day's reason for the turns to fail; turns fail for
other reasons, and this is what stops the next burst of them costing a re-read
apiece. The record's picture moves when the re-read is taken, so the next
measurement starts from it rather than from a picture a failing turn never
replaced; the record also says the re-read is still waiting, and a refresh
nobody was told about is still a picture waiting, never one that landed. A
picture carried out of a failed turn is measured again before it is delivered,
because it can be any age by then: on 2026-09-23 one was carried through thirty
hours of failing turns. One that has itself fallen past the threshold is read
again, and the agent is still told everything that moved since the picture it
last received.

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
already made once. Measured over the seven days to 2026-09-22, a refresh happens
on about one management turn in forty and costs roughly $7.80 in re-delivered
bundle, against the 88 per cent of real conversation spend that goes on turns
whose prompt cache had expired before they began —
[the measurement](diagnoses/yoyodyne-ifd-430-1-where-the-conversation-spend-goes.md)
says what a turn actually costs and which knob moves it. Set the threshold for
how old you are willing for the advice to be, and look at the recurring-task
intervals for the money.

It was never frozen entirely. Every turn carries what you did through the
harness since the last reply — the runs you started, stopped, and redirected —
so `/work`, `/stop`, and `/redirect` reach a resumed conversation, and reading an
item, surveying the open queue, and acting on any item all go to the tracker as it
stands rather than to that opening snapshot. A management role can also
[read one repository path](#reading-the-repository-at-a-recorded-commit) at the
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
worth keeping. `--new` replaces the recorded conversation: there is one per
product, so the previous discussion is not kept alongside it.
