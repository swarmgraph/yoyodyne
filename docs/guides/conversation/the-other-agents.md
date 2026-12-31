---
id: the-other-agents
kind: guide
title: Talking to the other agents
covers:
    - internal/chat
    - internal/exchange
    - internal/repositoryread
    - internal/rolecapability
checked_at: e2658a5c80ebe9c6657cb2ce137b90d44677c593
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
    at: 2026-12-08T15:48:42.350221Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5676, for document-5676.1 under the automatic approval policy
---

# Talking to the other agents

Part of: overview > conversations

For an operator who talks to a role other than the Lead Product Manager, or
wants to know what each role may do. It answers how to reach each agent, what
each may read and change, what the management roles remember, and how roles ask
each other questions.

`yoyo chat` is the Lead Product Manager, because product intent is where the work
comes from. Every other configured agent is reachable the same way:

```text
./bin/yoyo agent list                      # who is configured, and what each is doing
./bin/yoyo agent show architect            # one agent in full
./bin/yoyo agent memory architect          # what it remembers, with each memory's history
./bin/yoyo agent chat architect            # talk to it
./bin/yoyo agent chat development-manager --message "Decompose <item-id>." --json
./bin/yoyo agent pass technical-health-pm --focus "test quality"   # ask a program manager for a pass
```

The name is either the agent's configured name or the role it fills, and a role
two agents fill is a question rather than a request: name the one you mean. The
name you give is the agent that answers — its persona and its model, not its
sibling's — and the role it fills is what decides its authority. An agent
filling an activated
[role definition](../configuration/configuration-roles.md#protected-role-definitions) is that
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

The exception is an agent configured to
[hold side threads](../configuration/conversations-and-reach.md#queueing-a-question-or-holding-it-on-a-side-thread).
A `--message` that finds such an agent mid-turn is answered beside that turn
rather than after it, on a side thread with its own record and its own lease, and
the answer says so. What comes back is the agent's judgment and never an action:
a side thread creates, decides, proposes, and admits nothing, and anything it
promised is tentative until the main conversation — whose next turn reads what
the side thread concluded, as memory rather than as dialogue — ratifies or
adjusts it. Commands and decisions never go aside; they reach the main
conversation and wait for it as they always have.

The one thing it will not do is carry on through a conversation replaced
underneath it. An agent has **one** record, so `yoyo chat --new` elsewhere does
not sit alongside the open conversation — it replaces it. The open one notices at
your next message and ends, saying so, which protects the new conversation from
being overwritten in turn. The new conversation has already
[taken over what the displaced one had not finished](how-fresh-the-picture-is.md).
What the open one cannot do is give you the displaced discussion back:
by the time anything notices, it can no longer be resumed. Its event log stays on disk under its own conversation identifier, so
what was said is still recoverable, but nothing points at it. Start a new
conversation from the window you are actually in.

**Every role applies the standing goals to everything it writes and every
decision it makes**, whichever goal the work item or its lane serves. The
standing set is read from the goals documents' `Standing goals` section
under the configured `product.specifications` home, delivered as authoritative
product intent. In Yoyodyne, [the standing goals](../../product/goals/v1-goals.md#standing-goals)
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
| Lead Product Manager | yes | admits (governed by [`approvals.work_items`](../configuration/goals.md#what-reaches-the-queue)), orders, attributes, labels, parks and releases, closes, retires, [repairs stale state](proposals-and-the-backlog.md#backlog-state-that-has-stopped-being-true), [ends a directive](steering-the-work.md#directives-and-the-work-they-pause) | yes, [labelled as description](#reading-the-repository-at-a-recorded-commit) | brief and goals: proposes, never writes |
| architect | yes | two notes on an item and nothing else: the note recording that a document revision agrees with it (the harness writes it from her `agree` action, and refuses it where the item has changed since the time her reading of it gave), and the note that recording what became of [a report addressed to it](../reporting/what-agents-report.md#whom-a-report-is-for) puts on an item it names as covering one of the report's requests | yes | designs, decisions, invariants: decides, and you record |
| development manager | yes | creates and links **only underneath admitted work**; updates and labels items; records [the agreed passages an item serves](../configuration/goals.md#the-agreed-passages-an-item-serves) and [the documents it builds](../configuration/goals.md#the-documents-an-item-builds); records triage decisions on stopped work; and, recording what became of [a report addressed to it](../reporting/what-agents-report.md#whom-a-report-is-for), puts a note on an item it names as covering one of the report's requests | yes | none |
| developer, reviewer | yes | nothing | no | none |
| [program manager](../../designs/program-manager.md) | yes | admits (governed by [`approvals.work_items`](../configuration/goals.md#what-reaches-the-queue)), attributes, updates, labels, reparents, orders, parks and releases, and links **only inside its own lane** — [the lane label, read off the item as each action runs](program-managers.md#a-program-managers-lane); never closes, retires, or records triage | yes | none; it rewrites [its lane report](program-managers.md#a-program-managers-lane-report), which is kept under the state root rather than in the repository |

The Lead Product Manager's admitting is the one row a setting moves, and it moves in
one direction only. `approvals.work_items` decides what may reach the queue
without you, and at `human` — the shipped value — it refuses the direct
admission as well as the automatic one, because an approval the proposals waited on
while this door stood open would be no approval at all: the Lead Product Manager reaches both,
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
docket](deciding-stopped-work.md#deciding-what-becomes-of-stopped-work) below.

The architect owns the designs, the decision records, and the invariants. It
still cannot write — on Claude Code it can only read its clean checkout of the
target branch, with the reviewer's reading tools, and on Codex it reads only —
and a design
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
document from a conversation](../documents/writing-a-document.md).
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

## Reading the repository at a recorded commit

The three management roles — Lead Product Manager, architect, development manager —
and the program manager can have the harness read the repository for them. It is the same arrangement
the tracker has: the role names a path in a bounded block, the harness performs
the read, records it, tells you, and hands the content back as evidence before
the reply finishes. The role still has no filesystem. What was refused with the
tools was arbitrary execution and a role that a document could talk into
opening the next one; one path resolved by the harness's own Git is neither.

**The reviewer and the developer are unchanged.** Neither holds the capability:
the reviewer's inspection evidence is the change, and it stays diff-scoped;
the developer's is the worktree it is given inside a run. A conversation with
either that names a path is refused by the harness, and nothing is read.

## The architect's clean checkout

The architect's conversation has a checkout of the target branch of its own,
kept by the harness as
[the ruling on the architect's access to the code](../../decisions/architect-reads-a-clean-checkout.md)
says. It is `architect-main` under the worktree root, beside the run worktrees,
detached at a commit and holding only what Git tracks there: never your own
checkout, which may hold work you have not committed. The architect reads it
with tools of her own, the reviewer's reading tools and no more, and the
bounded reads above remain the way to put a file's exact content on the record.

No other role's conversation keeps one, and a checkout named for any other role
is refused before the provider is asked.

## What the management roles remember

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
a whole name, ignoring case: `proj-4` is named by "see proj-4." but not by `proj-43` or `proj-4.1`. A memory
that would be given in full but whose bound is spent is listed only, and the
turn names it as such. Every other memory is listed only, so no turn starts
with more than 24 KiB of memory; the role loads one it needs by naming it in a
`yoyodyne-memory` block as `{"action":"load","memory":"<name>"}`. What an agent's side threads concluded still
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

```text
the Lead Product Manager recorded memory "checks-are-slow" (revision 1)
```

```text
the architect loaded memory "deploy-notes" (revision 3, 1204 bytes)
```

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

## Roles asking each other things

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
[program manager](../../designs/program-manager.md), whose requests to the architect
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
the one it asked from; the role that answered cannot. While a thread is open,
what waits on open questions, such as an epic, waits on it: on the answering
role while its latest round has not come back, and on the role that asked once
that round came back, answered or failed, because nothing asks it again on its
own and only the asker can ask again or close it. A thread every work item of
which is closed holds nothing, even before
[the maintenance sweep](../clearing-up-after-interrupted-runs.md) closes it, and
its record then says why it was closed.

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
rung to use instead. The question is also checked for a step you can take,
as a handling or an escalation naming you is
([steps only you can take](../steps-only-you-can-take.md#where-a-finding-that-needs-your-hand-goes)):
under `protected-file` it has to name a file, or the `intake` section of the
project's configuration, that exists and is beyond every grant; under
`own-hold` a hold of yours that still stands; and under no reason may it ask
you to restart part of the product. One that fails is handed back to the role
saying why, and is not put to you. That report is what reaches you, in [the
pile you read](../reporting/what-agents-report.md#what-agents-report-and-where-it-reaches-you) and the
summaries built from it; the ask opens no exchange, the question is listed with
the reply as well, and the role carries on without an answer. An ask of you with
no such report is refused, because nothing would carry it to you. One that names you without
such a reason is refused and handed back to the role with the rung it takes the
question to instead — the development manager for a developer, the Lead Product
Manager or the architect for the development manager, the Lead Product Manager
for a program manager or the architect — and the rest of its reply is carried
out.

**Every exchange is opened with a hard limit on rounds**, which is
[`exchange.max_rounds`](../configuration/conversations-and-reach.md#how-long-one-role-may-ask-another) and defaults
to ten. The limit is copied onto the exchange as it opens and is durable with it,
so neither a process dying nor an edit to the configuration lengthens a thread
that is already running long. Reaching it is not a silent cutoff: the exchange
closes as unresolved and is escalated to you as a report at warning severity,
naming what the two roles did not settle. That is the one way this fails — two
judgement models deferring to each other politely for ever — and a limit that
ended the conversation quietly would hide exactly the case worth seeing.

**What an exchange cost is reported beside the rounds it took**, wherever one is
read. Rounds alone say how long a conversation went on and cost alone says what
it came to; the question you actually have — was that worth it — is answerable
only from the two together.
