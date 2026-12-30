---
id: writing-a-document
kind: guide
title: Writing a document from a conversation
covers:
    - internal/artifact
    - internal/chat
    - internal/orchestrator/documentpublication.go
checked_at: 10b36638713692878d2a8312c19d63b93d5786a0
built: built
parent: documents
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-12T07:02:40Z
    reason: 'Moved from the section of docs/artifacts.md of the same name into the guides folder (splitting the artifacts guides, the first piece, yoyodyne-9hg1.2). The text is moved word for word, with an opening paragraph added and its links repointed for the new folder.'
---
# Writing a document from a conversation

Part of: overview > documents

This guide is for an operator whose project's roles write their own documents:
the Lead Product Manager's brief and goals, and the architect's designs,
decision records, part descriptions and guides. It answers how a document a role
writes in its conversation reaches the repository, which documents are put to
you and which are confirmed without you, how one waits, is held, is revised or
is taken back, and what happens when its run is refused, stops, or finds the
document changed underneath it.

A document the owning role drafted used to reach the repository by hand: fenced
Markdown in a reply, your approval in prose, and then you or an agent of yours
working out the path, writing the frontmatter, and committing it. The drafted
content was rarely the part that went wrong — the transcription was.

So a document is written the way work is proposed. Ask the Lead Product Manager
for the goals or the architect for a design, and what comes back is prose you
read plus a typed action carrying the document. The harness checks ownership
and the document's home before confirming anything.

A revision that changes an agreed passage, such as a goal, a rule or a
decision, also says what became of each one it changed: it was already true,
existing or new work covers it, something else in the document replaces it, it
was declined, only its wording changed, or it is still open and names the role
that moves it next. A document that leaves one out, or names work the tracker
does not hold, goes back to its writer in the same message. So does one naming
work that says it serves
[other passages of the document](../configuration/goals.md#the-agreed-passages-an-item-serves)
and not that one. The role is told of
its own open edits at the top of every turn and records what became of one with
a settle, which changes no text. You are not asked about a settle; it lands
through a reviewed run like the documents below. Only where no run can carry a
document, as in a project with no independent reviewer configured, does a
settle wait for your approval, and it is then written into your checkout. A
document holds at most 50 open edits. The fields these are kept in are described in
[the artifact settings](../configuration/artifacts.md).

A revision that changes such a passage in more than wording also [says what the
change affects](#what-a-change-to-an-agreed-passage-affects), and may ask you one
question. One that does waits for your approval whatever the policy below says.

With an automatic policy, such as `approvals.designs: automatic`, the harness
confirms any other saved document without asking you. Before it does, it holds the
document to the checks its landing run would fail it on that can be told from
the document and the repository: its words and links, and the document tree's
rules — its size against its level's limit, its covers inside its parent's, a
parent still covering what its children cover, and no file covered by two part
descriptions. A document that would newly break one goes back to its writer,
naming each rule, and no run is opened for it. Otherwise it records `by: harness` and
the policy name against the revision, then opens a run carrying exactly the
owning role's document, with permission to change only its file. No developer
rewrites it. The document's checks and an independent reviewer judge that
candidate, and it lands through the normal integration path. The primary
checkout is left clean.

That run is a document landing, and it is counted on its own: at most
`execution.document_landings` of them (two by default) go at once, and none of
them takes or waits for a developer slot, so a design is never stuck behind
development work and no development run waits on a design. Only a change whose
every path lies inside the artifact homes — the product specifications with
their goals, the designs, the decisions and their invariants, each home's
`README.md` included — or inside `docs/parts`, where part descriptions are
filed, or `docs/guides`, where guides are filed, lands this way; anything else is refused from it before
any check runs. Its checks are the project's `document_checks` where it declares
any, the tests that read the governed documents rather than the whole suite,
and the full `checks` where it declares none; see
[the document checks](../configuration/runs.md#the-document-checks). The record of the
checks that passed names the list they ran, and the promotion refuses them if
that list has changed since. The run's record says it was chosen by the owning
conversation, naming the conversation, the document, and the turn it was
written in.

That needs `approvals.integration: automatic` too, because a reviewed run lands
only where the project integrates automatically. Where it is `human`, nothing
is confirmed by policy and you are asked as below, whatever the document's own
policy says. A project that keeps its documents in a
[companion intent repository](../configuration/finding-the-configuration.md#keeping-the-intent-outside-the-repository-too)
lands a document its automatic policy confirms through a run cut from that
repository's target branch, which runs that repository's own checks and an
independent review
([the companion intent repository's checks](../configuration/runs.md#the-companion-intent-repositorys-checks)).
Only where that repository is not at the path `intent.repository` names, so no
run can be cut, is the document held rather than landed: it stays confirmed and
saved, the owning role is told once what holds it, `yoyo status` lists it as
needing your hand, and it is tried again at each later message. A document you
landed by hand is found on that repository's target branch at the next message
and its place is given back; `/landed <document> <commit>` records one the
harness cannot find there by the commit you name, and `/drop <document>
<reason>` stops offering one. A document confirmed while integration was automatic, whose run
had not started when the setting changed, is put to you the same way, and the
owning role is told.

A run that cannot start or finish — the primary checkout has uncommitted
changes, say — never holds up the conversation. The confirmed document stays
saved, the owning role is told what is holding it, and it is tried again at the
next message without being written again.

A run that cannot start because every document landing is taken is not a
failure. The document is kept as waiting for a landing, in the run store beside
the runs it waits behind, and the owning role is told once. A watching session
(`yoyo work --watch`, which `yoyo start` runs) starts it as soon as a landing
frees, whatever the developer slots hold and without waiting for a message in
the conversation; a run already going is never stopped for it. The conversation
still offers it at its next message, and whichever reserves the landing first
runs it — the same document is never given two runs, across a restart too.
`yoyo status` lists a waiting document under the not-startable line, beside the
ready work waiting for a developer slot, naming the document and the role that
owns it.

A document can name the work items it is the design or ruling for, in its
`answers`. The harness writes the document into each of those items' notes as
soon as it is written — what it is, whether it has been sent, and its text, cut
at 16 KiB with a pointer to where the whole of it is kept — so a developer can
start from it before it is published.

The owning role can also put a hold on sending one document, naming the work
item whose closing lifts it and why — a fix to publication itself not yet
merged, say. A hold delays only the sending. The document is written, kept in
the conversation's record ready to send, and noted on the items it answers like
any other; it is not put to you, and the role is told it is held and why. At
the first message in that conversation after the named item closes — a
recurring pass's message counts — or at a watching session's first offer of
it after then (below), whichever comes first, the harness checks its links again, against
the target branch as it stands then rather than the checkout it was written
from. Just after a change lands through GitHub the local target branch can still
be behind it, so the check reads the local branch where it holds the commit the
item's change landed on, and otherwise the last copy fetched from GitHub where
that holds it; where neither does yet, the document stays held, the role is told
why, and it is checked at a later message, never handed back because a branch
was behind. An item with no recorded landing, such as one closed without a
change, is checked against the local branch as it stands. Where every link leads somewhere it sends it from the kept text, and
the role does not write it again. Where a link still leads nowhere, it is not
sent and no run is opened: it goes back to the role naming each broken link and
its line, its place among the held documents is given back, and the role writes
it again, mended. Because no run was opened, this is not one of the three
returned runs that stop automatic publication. A check that cannot be run at all
lets the document go on with a notice to the role, and the run landing it still
runs every check. A hold naming an item the tracker does not
hold is refused, because nothing could lift it. A conversation keeps up to four
held documents beside the eight that may wait for a decision or a run, so a role
waiting on such a fix goes on finishing designs. A held document is let go only
while fewer than eight places are taken (see below for the documents that take
none): when several holds lift at once, the rest
stay held, the role is told why, and they are sent as the waiting ones settle. A recurring pass's record says
an item whose finished document is held is *held for sending*, not ruled; see
[the status line for recurring passes](../reading-where-things-stand.md#recurring-passes-over-conversation-work).

**A watching session offers a held-back document without waiting for a
message.** A document held back by something other than you — its earlier
revision or another copy still being published, its owner's hold until an item
closes, every waiting place taken, or a hold after returned runs the development
manager has since released — is otherwise looked at again only when its
conversation next takes a message, which may be hours away. So a watching
session (`yoyo work --watch`, which `yoyo start` runs) offers each conversation
holding such a document at its pulls, at most once every five minutes: it takes
the conversation's hold without waiting for it, opens the conversation with no
call to the AI provider and no turn, runs the same step a message starts with,
saves the conversation, and puts it down. A document nothing holds back any
more is confirmed and its reviewed run started, or it joins the documents
waiting for a document landing, exactly as at a message; one that still waits
stays as it was. A conversation in the middle of a turn is skipped and offered
at the next pull, since that turn's message runs the same step. A document whose
kind, or the project's integration setting, puts it to you is left for you, as a
message leaves it. What became of each document is told to the role at its next
turn, as before; nothing wakes the role for it. Your pause, the intake hold,
and a session draining to restart onto a new build hold the offers back, as
they hold back the documents waiting for a landing, and the time of each
conversation's last offer is kept only in the session's memory, so a restarted
session offers each at its first pull. The design is
[sending a waiting document without waiting for its writer's next turn](../../designs/confirming-waiting-documents.md).

This also applies to documents already waiting in a conversation's store:
when that conversation resumes, the harness uses their saved identities and
content before asking the role to write anything else. Confirmation and the
complete candidate are saved before the run starts, so a restart continues
the same run rather than losing the document or landing it twice.

Each role keeps one waiting revision per document, and at most eight waiting
documents. A ninth is not refused: the harness keeps it, counted with the held
documents among the four it keeps apart, tells the role it is kept and does not
need writing again, and sends it at the first message, or a watching
session's first offer, after one of the eight is settled. Only a document beyond both limits is refused, with that reason, and
nothing is recorded.

Not every waiting document takes one of the eight places:

- A document whose run passed its checks and the independent review, and whose
  change only waits in the merge queue, takes no place. If the queue hands it
  back to be built and checked again, it counts again. A role that is then over
  eight keeps every document it has; only a further new document is kept until
  it is back under the limit.
- A document confirmed and waiting only because epic mode will not publish it
  still takes a place from every new document except one that answers an item
  of an open epic, or covers code one changes. That document is never kept back
  behind them, and the role withdraws nothing to make room for it.
- Whatever they wait on, a conversation's record keeps at most sixteen waiting
  documents, so a document past that is kept until there is room even when it
  would otherwise take no place.
- Documents kept until there is room are sent oldest first, each as soon as a
  place frees, whether that happens at the role's next message or when the
  scheduler next looks at the conversation, a restart in between included. The
  role does not write them again. If the conversation's record cannot hold a
  kept document at all, it is not dropped: it is handed back to the role with
  the reason, and shown with its text among the documents handed back.

The list of waiting documents and the refusal both say how many places are
taken and by which documents, which of those wait only on epic mode, and which
documents wait only in the merge queue. A new
revision of a document already waiting takes that document's place rather than
another, and where it goes depends on the revision before it:

- If that revision's run has not started — it waits to be confirmed, for you, or
  for a document landing to free — the new revision replaces it. The earlier one
  is taken off the wait for a landing, so no queued start can publish it, and
  the role is told which revision it replaced.
- If that revision's run is going, the new revision waits behind it and is sent
  once that run ends. A run that passed the document and whose change waits in
  the merge queue counts as going: it is not handed back, and the role, the
  work item the run is recorded against, and `yoyo status` each say it waits in
  the merge queue, naming the queue entry and the pull request. The new
  revision makes its document take a place again while it waits.
- If the process running that revision's run stopped before the run ended — at
  a move onto a new build, for instance — the harness's next reconcile sweep ends
  the run, says why on its work item, and the role's next message runs the same
  text again as the next attempt and tells the role why. Nothing about the
  document was judged, so nothing needs writing again, and later revisions no
  longer wait behind a run nobody is driving. A run that paused on purpose —
  under your hold, until a usage limit resets, or waiting on a directive — is
  not one of these: it is left for its conversation to continue.
- If that revision's run ended without landing it — the independent review
  refused it, a check failed, or the run stopped short of the target branch —
  it no longer counts as the document's waiting revision, and the new revision
  opens a fresh run at once.

A document is published by one run at a time, wherever its revisions come
from: another conversation of the same role, a retry the development manager
decided, or an approval given with `yoyo artifact approve`. While any run of a
document is still going, or has passed and waits in the merge queue, no other
revision of it starts a run. A revision not yet confirmed stays unconfirmed, so
it is confirmed against what lands rather than the copy it replaces. A revision
already confirmed is kept waiting, and a watching session passes it over until
the copy ahead of it lands or is handed back, then starts it once. The owning
role is told once what it waits for: which earlier copy, its merge queue entry
and pull request, and since when. Its list of waiting documents says the same,
and so do `yoyo status` and the dashboard, under the not-startable line.

Every publication is recorded against a work item: the one the revision's
reason names first ("<item-id>: ..."), or, where it names none, an
item the harness files when the publication's first run starts. That item names
the document and the role that wrote it, is marked as that role's
conversation's work so no developer run is started for it, gets the run's
start, stops, and end in its notes, and is closed when the document lands.

Every document a role writes is answered by its next turn: recorded and where it
waits and why, then confirmed, refused with the reason, or how its run went. A
write the harness recorded and never answered — a process that stopped between
the two — is reported as a harness defect when the conversation is next used,
and answered then.

A role can see and take back its own waiting documents without anybody relaying
them. In the same block it writes documents with, `"list":true` asks for each of
its waiting documents — the document, the revision, when it was written, and
where it stands: waiting to start and why, running with its run named, or handed
back with what the run said — and for the latest revisions runs handed back.
`"withdraw":[{"write":"document-12.1","reason":"why"}]` takes back one whose run
has not started, or one a run handed back, recorded under the role's own
authority with its reason. A document whose run is going cannot be withdrawn,
and neither can one written in another role's conversation. Either request may
stand in the block without a document. Where a conversation still holds two
revisions of one document from an older build, the next message keeps every
revision whose run has started and the latest of the rest, gives the others'
places back, and tells the owning role which was kept.

While epic mode is on, every document a role writes has to be inside an open
epic: it names the open epic, or an open member of one, in `"answers"`, or
lists in `"covers"` code such a member changes — the paths its text and the
documents answering it name, and the paths its runs changed. A write that does
neither is refused when the block arrives, before anything is recorded or
checked, and the refusal lists the open epics and up to twenty of their open
members, those waiting on the writing role first, so the role writes it again
in the same reply naming one. A write inside only through the code it covers is
not made that member's design or ruling: the role is told which member its code
matched, and that member is kept with the document so its run may start. Every
turn of a role that writes documents opens with one line naming the open epics
and how many open members each has. A document confirmed before epic mode began
and kept waiting since, because it named nothing inside, is tied to what it
serves with `"tie":[{"write":"document-12.1","answers":["item-id"],"reason":"why"}]`:
each item named must be an open epic or an open member of one, or nothing in
that entry is done; the items are added to what the document answers and its
notes are written on them, and its run then starts with the text as it was
confirmed — no new revision, no new confirmation and no second check of its
words. A person's own command or edit by hand is never refused for the epics.

One more revision is let through without naming an epic: one that only adds the
links its document is missing to its children. The writing role has to own an
open [follow-up](../../designs/missing-child-links-reach-their-owner.md) for
each child it links to, and, compared line by line with the document's copy on
the target branch, the revision may only add lines, each holding a link to one
of those children. The harness's own header and `Part of` line are left out of
the comparison. Its run is not held for the epics, and its reviewer is told why
it was let through and to refuse anything more. A revision that also changes,
moves or removes another line, adds a line with no such link, settles an open
edit, or sets a different title, parent or `covers` is refused as any write naming no epic is,
and the refusal says what else it does. Such a revision still waits its turn
where the conversation's places for waiting documents are all taken. The line
that opens the role's turn and its instructions for writing a document both
name this exception.

Whether or not epic mode is on, the answer to a write names each child document
the written text does not link to, by title, id and path, and asks for a line
for each in this revision or the next. Where the written document's own parent
does not link to it, the answer names that parent and says its owner will be
asked for the line once the document lands. Neither refuses the write, and where
the document tree on the target branch cannot be read the answer says so. The
answer to a settle says none of this, because it changes no text.

A policy that is not automatic retains operator confirmation. A document of
the product's intent — anything governed by `approvals.brief` or
`approvals.goals`, which takes in the non-goals, the operating rules, and every
document filed in the specifications directory — answers to neither setting.
A creation or revision of one that the Lead Product Manager recorded as
`intent: consistent`, with the directing work item opening the reason, is not
put to you: it is recorded as approved by her, naming her and that item, and
lands through a reviewed run as a confirmed document does — left on its branch
for you to merge where `approvals.integration` is not `automatic`, as every
change there is. One she records as `intent: consistent` whose reason opens
with no work item, where that is all that keeps it from being hers, is not put
to you either: it goes back to her in the same reply, saying its reason must
open with the work item that directed it, and nothing is recorded until she
writes it again. Any other creation or revision of one is put to you, however
those settings are set, and so is a new goals document or brief, or a revision
of either that adds or removes a goal or was not approved as it stood before
it, whatever it is marked and whatever its reason opens with.
For the documents put to you, you are shown what would happen and the document itself,
and asked about each one on its own, in order, with a count:

```
document document-4.1 · create v2-goals (goals) in docs/product
  title: What v2 is for
  because: drafted with you in this conversation

  # Goals
  ...

Approving document-4.1 records your approval in it and lets the harness create
v2-goals (goals) in docs/product in the repository; declining it records why,
and nothing is written.
create v2-goals (goals) in docs/product (1 of 1)? [y approves it; n <reason>
declines it; ask <question> asks the Lead Product Manager about it first;
anything else leaves it waiting]
```

`ask` followed by a question, or anything ending in a question mark, sends the
question to the role that wrote the document and leaves the document undecided;
it is put to you again once the role has answered. An empty answer, or one the
harness does not recognise, declines nothing: the document is left waiting and
put to you again after your next message. A decline keeps the whole of what you
typed as its reason.

On your `y` the harness prepares the document itself: it generates the
frontmatter the contract requires for the artifact home, records the revision
under the role that wrote it, and records your approval against that revision.
It then lands exactly that file the way a document confirmed under an automatic
policy lands, through a run with its own checks, an independent review, and the
protected merge through a pull request; everything said below about such runs
holds for it. Nothing is written into your checkout and nothing is yours to
commit. The result names the run, `yoyo status` shows it until it merges, and
the run starts before the command or prompt returns, so what it came to is said
to you as well as to the owning role; with `--json` it is carried as
`published`. Once it merges, `yoyo artifact show
v2-goals` reads back exactly what any hand-written document reads back as,
because it is one. Only `n`, `no` or `decline` declines it, with what you said
kept as the reason; any other answer leaves it waiting, as described above.

Nothing about that widens what a role may do. The write goes through the same
ownership boundary every other change to these documents goes through, so the
architect cannot write the goals and the Lead Product Manager cannot write a
design — each proposes to the other instead. Each kind also has one home and is
written only there: the brief, the goals, the non-goals, and the operating
rules go under `product.specifications`, designs and specifications under `product.designs`,
decision records under `product.decisions`, and the overview at
`docs/overview.md`. A role is told which of those its
own kinds go in rather than being handed the list, so a design filed under the
Lead Product Manager's home is refused even though that is an artifact home — it
is not the one a design is filed in.

A kind the role does not own, a document filed anywhere but its kind's home, a
revision of a document that belongs to another role, a revision of one that was
superseded or retired, a retire of a document other files still link to, and a
block the harness cannot read are all refused before anything is written, and
you are never asked to approve one. A revision naming a
document nothing records is refused the same way, saying that a document which
does not exist yet is created rather than revised — and a creation over an id
something already answers to is refused for the mirror of that reason. A role
that owns no document at all — the development manager, the developer, the
reviewer — cannot write one under any circumstances.

A document is also read, as it is written, for what the checks of the run
landing it would refuse in it: a coined word or compound that `docs/terms.md`
does not define, and a link to a file or heading that is not there. Each one
found refuses the document the same way, naming the rule, the word or link, and
its line in the body the role wrote, so the role rewords it in the same message
rather than a run later. A repository with no `docs/terms.md` is checked for
links alone. A check that cannot be run at all lets the document through with a
notice to the role, and the run landing it still runs every check either way.

A document held until a work item closes, described below, is the one
exception for links. It may link to what that item lands — a design pointed at
a guide a pending move creates, say — so a link to a file or heading that is not
there does not refuse it. The role is told, in the answer to its write, each such
link and its line, and that the links are checked again when the document is
sent, so a mistyped link is still caught while the role holds the reasoning. A
coined word still refuses a held document.

A readable document submission that the write gate refuses does not fail the
conversation or its scheduled pass. The other tracker actions, reports, and
memory writes continue. The role receives the refusal reason and the identifiers
and names of any waiting documents in a further round of the same message. If
that round submits another refused document, its refusal waits in the durable
conversation for the role's next turn instead of starting another round. The
limit remains eight waiting documents, not counting those only in the merge
queue, with up to four more kept until there is room; a refusal confirms none of
them.

A revision is the same action, carrying the document whole, which may be up to
128 KiB, or carrying one section. A role reads a file longer than one read
returns (48 KiB) in parts, naming `"offset"` for the next one. The documents one role keeps waiting
also share 512 KiB of the conversation's record, counting a confirmed document
twice, because it is stored as written and as confirmed; a document that would
take them past it is refused with the reason, and is not kept until there is room. A revision that
names a `section`, by its heading as the document writes it, carries only the
new text under that heading, its subsections included; the harness reads the
rest of the document from the copy in the project's checkout when it confirms
the revision, replaces that section, and leaves every other byte as it was. It
is confirmed and lands through the same reviewed run as a whole revision, bound
to the copy it was spliced into, so a target branch whose copy has changed since
stops the run as any revision's would, as said below. A heading the document does not have, or has twice, is refused when the
role writes it, and so is replacement text carrying a heading at the section's
own level or above, because that would change the document's shape rather than
one section of it. As it is written, a section revision is checked for coined
words and links as the whole document it leaves, so its new text may link to a
heading elsewhere in the document; only what the new text holds refuses it,
named by its line in the text the role wrote.

Asked of a conversation, a revision reads:

```sh
./bin/yoyo chat --message "revise the second goal to name the adoption path"
./bin/yoyo chat --message "approve document-5.1"
```

Deciding it as its own message is what makes this work outside an interactive
conversation: the drafted document is recorded with the conversation, so it
survives the process that wrote it and your approval names it hours later. An
approval sent as a message has to name the document — a bare "yes" decides
nothing, because a message is not an answer to a question you were just asked.
What is left undecided when a conversation ends is named on the way out.

**A document that something judged returns to its owner.** When a check ran
and failed, the independent reviewer refused the document, the change touched
a path it may not, or the target branch moved under the approved document
before it could be promoted, the owning conversation receives the review
findings, failing check and its output, or conflicting paths. The owning role is named as the one to revise it; no
developer or operator is asked to repair it. A revised submission opens a fresh
run for that content. After three such returned runs for the same document in
that conversation, automatic publication stops. The owner receives that reason
and must revise its plan, and its next revision of the document is kept, unsent,
for the development manager. Her list and `yoyo status` say which document it is,
who wrote it, and why it is held. Her list also shows the held revision, the
writer's reason for it, and each of the returned runs that stopped publication,
by name and with what it found, oldest first. A conversation recorded by an
older build kept only the last returned run's findings, so for a revision held
there the list shows those findings and says the earlier runs' were not kept,
and once a later run is returned it lists that run and says how many before it
are not shown. The list is given
to her on every turn of her own conversation as well as on her pass, so a
document she is asked about there is decided on that evidence. Where the list
cannot be read, the turn says so rather than leaving it out. She decides it with the `held_document` action
in her conversation: `release` starts one reviewed run of that revision, at the
writer's next message or a watching session's next offer of it, whichever comes
first, and `decline` sends nothing. The decision and its reason
are recorded on the revision, and the writer is told at their next turn. If the
released run is returned, the next revision is held again. You are not asked, and
`approve` and `decline` are refused on a held revision. A decision she makes
while the writer's conversation is in the middle of a turn is not refused: it is
kept in a file of her own beside her conversation's record, the document leaves her list, and the
writer's conversation carries it out once that turn finishes, at the end of the
round or at its next message or offer. At a later message she is told when it
was carried out, or why it no longer applies, such as the writer having replaced
the revision during that turn, in which case the new revision is on her list to
decide. A second decision on a document with one kept is refused as already
decided. A new revision replaces the one held and is
held in its turn, with one exception. A revision written against a newer copy of the document on the
target branch than the copy the last returned run was written against opens a
fresh run and starts the count of returned runs again from zero; the run
records the commit that made each of the two copies. A revision written against
the same copy is held, and the reason says so.

**A document whose linked documents changed returns to its owner before any
run.** Before a publishing run starts, a confirmed document is compared with
every document it names as one it supports and every document it links to in its
text. If one of them was revised after the document was confirmed, no run opens:
the owning conversation is told which documents changed and when, in your local
time. The owner writes the document again, revised where it no longer agrees, or
with its text as it is and a reason saying it still agrees; that is confirmed
afterwards and published. Nothing counts toward the limit of three returned
runs, because no run judged the document. A settle is not compared this way,
because it changes no text. A retry the development manager
decided has no conversation holding it, so the owning conversation is told
directly. An approval given on the command line that waited for a document
landing and met a revised linked document opens no run either: every
conversation of the owning role is told, and the approval is given again with
`yoyo artifact approve` once the document is settled.

**A run that judged nothing is run again.** A run stopped by something that
says nothing about the document — a check stopped by a time limit, a forge or
network error, the machine or the harness stopping — is not a return. The
harness starts another run of the same confirmed text at the next message, up
to three runs in all, and the owner is told it does not need to write anything
again. The next run waits only for a free document landing
(`execution.document_landings`), after a check time limit as after any other
such stop, and never for developer runs, which a document run does not count
against; the run's record says what it waited for. A retry that finds every
document landing taken waits for one the way a first run does, and a watching
session starts it as one frees. If all three runs stop that way, the last is handed to the
development manager as a stopped run, with the confirmed text kept on its
record, rather than back to the owner. A document whose publication had already
stopped over such runs is published again from its kept text the next time its
conversation is opened.

**A document whose copy on the target branch changed is not run again.** A run
cuts its checkout from the target branch, and if that branch's copy of the
document is no longer the copy the text was written against — usually because
a later revision of the same document landed meanwhile — the run stops there
and goes straight to the development manager as a stopped run. Running the same
text again would meet the same copy, so nothing starts it again on its own:
not the conversation, and not the harness after a retry. The run's record names
the document, the commit whose copy the text was written against, and the
commit the target branch now has.

**A newer copy of a document closes the pull request of the copy before it.**
When a document run opens its pull request, the harness closes the open pull
request of every earlier run of the same document onto the same target branch
that stopped without landing it — an earlier revision, or an earlier attempt at
the same text — with a comment naming the new pull request, and deletes the
branch it carried. A pull request for another document, one that merged, one
whose run is still going, and one whose run succeeded and waits for a person to
merge it are left alone. Pull requests that earlier copies left open before this
was built are closed the same way, the next time their document is published.

**A stopped document publication is the development manager's to decide.** It
is decided on the run rather than on its work item, so it is put on her list of
stopped runs as a run that names the document, its pull request, and whether a newer stopped copy of
the same document exists or one has landed since. That list takes the run whose
attempts were all spent, as above, and also any document run that left its pull
request open and that its conversation will not land: an older copy whose pull
request a newer copy could not close, or a copy of a document that has landed
by another run. A conversation's latest copy joins the list once it has stood
stopped for `triage.stuck_merge_age`. She answers each with one of two
decisions, naming the run and no work item. `retry` lands the same confirmed
text again through a fresh run, which the harness starts as a document landing
frees, under the same checks and independent review, and whose record says it
was started on her decision; the stopped run's pull request is closed, since the
fresh run opens its own, and a fresh run that stops again without judging the
document is continued by the harness. A retry is refused before any run
starts when the target branch already carries a later confirmed revision of the
same document, and the refusal names that revision and when it was confirmed.
A retry whose text links to or supports a document revised since the text was
confirmed also opens no run when the scheduler starts it: the owner is told, as
described above, and writes the document again.
An invariant's file records no confirmations, so for an invariant it is the
copy's last revision, written after the text the run carries, that refuses the
retry;
retiring the run is what answers it. `retire` closes the pull request with her
reason and lands nothing. Both are recorded on the stopped run, and the closed
pull request carries a comment saying who decided what and why. Each run is
also recorded against a work item, the one named at the start of the document's
revision reason or, where it names none, the one the harness filed for the
publication, and the run's start, stops, and end are noted there.

**Where `approvals.integration` is not `automatic`, a document you approve
still goes through its reviewed run**, and the run leaves it on its branch, and
on its pull request where the project publishes, for you to merge, as every
change there is. Nothing is written into your checkout either way.

**A document you approve is written into your working tree only where no run
can carry it.** That is a project with no independent reviewer configured. There
the document is an uncommitted change in the
checkout the configuration points to, and committing it is yours under your own
identity. The printed result names that checkout and file, and `--json` carries
it as `pending_commit`; a document going through a run carries `publishing`
instead, naming the run.

## Naming the evidence for an agreed passage

A role that writes a document can name, in the same document block, what shows
that an agreed passage holds:

```json
"evidence": [
  {"name": "loan length", "passage": "p12.3", "kind": "check", "names": "make test", "test": "TestALoanIsAFortnight"},
  {"name": "reads clearly", "passage": "p12.3", "kind": "judgment", "names": "Whether the notice reads clearly"},
  {"name": "forge setting", "passage": "p12.3", "kind": "outside", "names": "The forge's loan setting", "reader": "development-manager"},
  {"name": "old check", "remove": true}
]
```

A `check` is one of the project's checks on main, written exactly as
[`main_checks` or `main_forge_checks`](../configuration/where-checks-run.md) has it, with a
test inside it where one is meant. A `judgment` is for you or the independent
reviewer. An `outside` entry is something outside the repository that the role
named as `reader` can have the harness read. The harness keeps the entries in the
document's header, and the document's page shows [what came of
each](../reading-a-document-page.md#whether-a-passage-has-been-checked). Removing
an entry and adding one of the same name replaces it.

Where a role says an edit is `already-true`, its `names` gives the evidence that
shows it: one or more entries of that passage, by name, separated by commas.

Where an edit's outcome named work, and that work has been closed for a day while
the passage is still not met or not checked, the harness files one warning for the
Lead Product Manager. It names the passage, the outcome, the work and what each
piece of evidence came to. It looks at each landing and at least once an hour, and
reports a passage once for each wording of it.

The harness hands the write back, naming each problem, when an entry:

- names a passage that is not there or not agreed;
- uses a name twice in one document, or a kind that is not one of the three;
- names a check the project does not declare for its main branch, or a test that
  appears in no file Git tracks there;
- names a reader that is not a role;
- is over 10 for one passage, 100 for the document, or 1 KiB in one text;
- is removed while an `already-true` outcome still names it;

and when an `already-true` outcome names no entry of its passage.

The role an `outside` entry names records what it found with `observed`, in the
block it writes to the tracker, naming the document, the entry, whether it held
and the read it rests on. The harness gives the role an identifier with each read
of the repository, the factory's health or the forge's settings, and refuses an
observation from another role or resting on a read it did not record.

A `yoyo` older than this field refuses a document that carries it, so bring
every running service and the installed command up to date first.

## What a change to an agreed passage affects

A role that changes an agreed passage in more than wording says, in the same
document block, what the change affects. The harness first works out what depends
on each passage changed: the agreed passages that name it as what they support,
link to the section it is in, or sit under it in the document tree, and the
admitted work the revision overlaps. The role then answers for each of them,
saying which of four reasons applies, or that none does and why:

| The word written | What it means |
| --- | --- |
| `goals-admit` | It would change what a goal admits or refuses. |
| `dependent-weakened` | It weakens or removes an agreed passage that another agreed passage, or admitted work, depends on. |
| `running-work-changed` | It changes a number, limit or exception in a way that would change work already running. |
| `leaves-contradiction` | It leaves two agreed passages contradicting each other. |

```json
"impact": {
  "passages": [{"passage": "p12.3", "answers": [
    {"document": "other-document", "passage": "p4.1", "why": "it still holds, because..."},
    {"item": "work-item-id", "reason": "dependent-weakened", "why": "what it loses"}]}],
  "follows": ["what follows once the change is built"],
  "question": {"asks": "the one question", "reason": "dependent-weakened", "unblocks": "what the answer lets go ahead"}
}
```

Where any reason applies, the revision asks you exactly one question, with its
reason and what your answer unblocks. It is confirmed only by your approval,
whatever its kind's approval setting says. Approving is your go ahead. Declining
is no, and the revision goes back to its role with your reason in full. A change
that raises two decisions is written as two revisions. Where no reason applies,
nothing is asked of you and the revision follows its kind's setting. You can read
and answer a question [on the document's
page](../reading-a-document-page.md#what-each-change-says-it-affects), or decide
it as you would [any document waiting on you](../what-waits-on-you.md).

The harness hands a revision back, naming each problem, when:

- a passage it changes, or something the harness found depends on one, has no
  answer, or something is answered for twice. What several changed passages share
  is answered for once, under any of them;
- a reason is not one of the four words, or an answer gives neither a reason nor
  why none applies;
- a reason applies and there is no question, or a question lacks its wording, its
  reason or what it unblocks;
- it asks more than one question, or asks one while marked as consistent with
  intent.

One revision answers for at most 50 passages and work items. Where several
changed passages have more than that between them, the role is told to split the
revision. Where one passage alone has more, the role answers for the first 50 and
adds a line under `follows` that speaks for the rest.

A new document, a retire and a settle carry no such account. A change [proposed by
a role that does not own the
document](../configuration/protected-paths-and-proposals.md#proposing-a-change-to-a-document-you-do-not-own)
may carry one, and the owner's revision that writes the change starts from it.
Once the revision is recorded, the account is kept on its `changed` line, and in
the file's Git history after that line is replaced. Revisions made before this was
recorded wait on nobody for the lack of it.
