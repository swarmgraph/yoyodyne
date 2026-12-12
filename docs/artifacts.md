# Artifacts, goals, and invariants

*For an operator maintaining the brief, the goals, the designs, and the
invariants. Part of [yoyo's documentation](../README.md#further-reading).*

## Artifact identity

The documents upstream of a work item — the brief, the goals, the designs and
specifications under `product.designs`, and the decision records under
`product.decisions` — each carry a stable identity in frontmatter: an id, a
kind, a lifecycle status, what they support upstream, and their latest revision
and approval, with every earlier one in the file's Git history. It is
the same model the invariants use rather than a second one beside it. The file
name is the id, an id that disagrees with its file name is refused, and two
files claiming one id refuse both, each naming the other.

```sh
./bin/yoyo artifact list
./bin/yoyo artifact show v1-goals
```

**Where these documents are kept.** By default they are committed in the
project's own repository, beside the code they govern. A project whose
configuration is [kept outside its
repository](guides/configuration/finding-the-configuration.md#keeping-the-configuration-outside-the-repository)
may keep them — the brief, the goals and every other specification, the designs,
the decision records, and the invariants — in a [companion intent
repository](guides/configuration/finding-the-configuration.md#keeping-the-intent-outside-the-repository-too)
instead: a Git repository of their own in the project's directory in the machine
home, which `yoyo init --external --intent` creates and `--intent-from` clones.
The homes keep their names; every reader of them, from `yoyo artifact list` to
the context a developer and a reviewer are handed and the management
conversations' picture of the product, resolves them in the companion repository
where the configuration names one and in the project's repository otherwise.
What they are does not change: a write that lands, an approval, and a revision
recorded from the command line land in that repository's checkout, for you to
commit there. The command says so, naming that repository rather than the
project's checkout; no run starts from it, so it does not say a run will refuse
to start over the uncommitted file the way it does for a write in the project's
own checkout.

**The specifications directory is authoritative whole.** Everything filed under
`product.specifications` — `docs/product` by default — is authoritative product
intent, not only the brief and the goals: the non-goals, and any other document
the Lead Product Manager files there, count exactly as much. Every role reads all
of it, labelled as such. The management conversations are briefed with every
document there, and every developer and reviewer is handed every document there
after the work item it is given. A `README.md` there is read as the directory
index it is, and what it says about who owns the documents filed there is
delivered as a rule. Each document there is an artifact with the identity and the
approval the goals have, and two of them that contradict each other are
[reported by `yoyo stale`](#what-a-change-upstream-leaves-stale), naming both. The
[configuration guide](guides/configuration/artifacts.md#product-specifications) has what is carried
where and what happens to a document that does not fit.

Your approval of one of these documents lives in the same frontmatter, and it is
recorded against the revision it was given for:

```sh
./bin/yoyo artifact approve v1-goals --reason "approved in conversation on 2026-08-17"
```

That is what makes an approved goal and a draft one different things to
everything downstream, instead of two identical documents whose difference lived
in a chat log. Because the approval names a revision by a number that is never
reused, a document amended after you approved it reads as
approved-and-amended-since rather than as approved — the approval still stands
for what you gave it for, and the document as it now reads is not that.

**An identity revision is not an amendment.** Giving a goals document's goals
[identifiers](#goals-and-what-work-serves-them) — adding the bracketed name an
entry opens with, or changing one — changes no goal's words, so it is recorded
as an `identified` revision rather than an `amended` one. Your approval stands
through it, admissions against its goals are exactly what they were, and
[`yoyo stale`](#what-a-change-upstream-leaves-stale) reports nothing for it. It
is the owning role's write and needs nothing from you:

```sh
./bin/yoyo artifact identify v1-goals --body-file v1-goals-body.md \
  --reason "yoyodyne-ifd.344 - goal identifiers recorded"
```

The body is the document below its frontmatter as it should now read, and it is
refused unless the only difference is those identifiers — one changed word, one
added line, and it is an amendment, which this will not record. It acts with the
authority of the role that owns the document, as `yoyo invariant` acts with the
architect's. Unlike an approval, which lands through a reviewed run, its write
lands in your checkout uncommitted, and committing it is yours.
A document edited by hand can record `identified` itself, as it can record any
revision; what the command adds is that its path to the action is one that
checks.

**Only a change of what the goals admit comes back to you.** A change is of
fundamental intent if the goals would afterwards admit work they refused before,
or refuse work they admitted; that is yours to approve. Anything else is a
consistent rewording or a decision the goals already delegate, and it is the
Lead Product Manager's to make. The mark applies to the whole specifications
directory — the brief, the goals, the non-goals, the operating rules, and any
other document filed there — and to a creation as well as a revision. Which one
a change is, is said on the revision itself: one the Lead Product Manager
records as `intent: consistent`, with a reason that opens with the work item
that directed it —
`yoyodyne-ifd.437.11 - the autonomy goal names the Lead Product Manager` — leaves
the document approved, leaves admissions against its goals exactly as they
were, and is listed by [`yoyo stale`](#what-a-change-upstream-leaves-stale) as a
rewording rather than an amendment. Written from her conversation, it is
recorded as approved by her, naming her and that item, and is not put to you:
that is how a document recording rules you already gave is created approved.
One recorded as `intent: fundamental`, and one that does not say which it is,
reads as amended-since — or, as a creation, as unapproved — and is put to you,
whatever `approvals.brief` or `approvals.goals` says: the default is yours, and
it takes the Lead Product Manager's recorded claim to move off it. Two changes
are put to you however they are marked, because they always change what the
goals admit: creating a goals document or the brief, and a revision of either
that adds or removes a goal; she is told which goal, and a goal reworded where
it stands is still hers. A revision of either that was not approved as it stood
before it is put to you too, because her approval would make goals you never
approved read as approved; `yoyo artifact list` says so of a revision recorded
that way. The reviewer of the run that lands a change she marked
consistent is told to test the mark and to refuse the change where it is wrong.
`yoyo artifact list` and `show` say which, naming whose approval a document
carries.
The [configuration guide](guides/configuration/artifacts.md#approving-a-document) says what else
the record has to carry for the claim to count.

What is
asked of you is otherwise your configuration's to say: `approvals.brief` and
`approvals.goals` are `human`, `approvals.designs` is `automatic`, and a decision
record is an account of how something was decided rather than a statement of
intent, so it is governed by `approvals.designs` as a design is. A document filed in the
specifications directory that is neither the brief nor the goals is asked for as
the goals are, under `approvals.goals`, whatever its kind. Setting either of
those two to `automatic` does not let the harness confirm a document of the
product's intent; that stays yours, or the Lead Product Manager's as above.

**Recording an approval gates one thing: what reaches the work queue.** An
unapproved document still loads, still governs what is downstream of it, and
stops nothing that reads it, and approving writes nothing but the approval — the
document itself stays the owning role's to change. What your approval of the
goals decides is whether work serving them is admitted without asking you, which
is [`approvals.work_items`](guides/configuration/goals.md#what-reaches-the-queue) to say:
it is `human` until you set it otherwise, and every item is put to you. Set it to
`automatic` and your approval of the goals document is what lets work serving
those goals into the queue — so a goals document nobody approved, and one amended
since you approved it, are documents nothing is admitted under — an identity
revision is not an amendment for this, so recording identifiers puts nothing
back to you, and neither is a consistent rewording the Lead Product Manager
recorded. Everywhere else
an amendment after approval changes what is reported about a document rather than
what is allowed. The
[configuration guide](guides/configuration/artifacts.md#approving-a-document) has the schema
and what is refused.

**An approval given on the command line lands through a reviewed run**, the
way a document approved in a conversation does (unless a document it links to
or supports was revised while it waited for a free document landing, in which
case no run opens and the approval has to be given again; see below): the run changes only that
document, adding your approval to its frontmatter, runs its own checks and an
independent review, and lands it through the protected merge, or leaves it on
its branch for you to merge where `approvals.integration` is not `automatic`.
Nothing is written into your checkout and nothing is yours to commit; the
command names the run and says what it came to. The approval counts from when
it reaches the target branch, as anything on it does. Only where no run can carry it
— a project with no reviewer configured — is the approval written into the
checkout the configuration points to, as an uncommitted change the command names
along with that checkout. A project that keeps its intent in a companion intent
repository has the run cut from that repository, with that repository's own
checks, and the approval counts from when it reaches that repository's target
branch.

A document in one of those directories with no usable identity is named on
stderr rather than governed under a guessed id, so a home you have not given
identity to yet says so. Nothing else changes for it: a specification with no
frontmatter is still read as product intent, because refusing intent somebody
wrote down is worse than reading it and saying its identity is missing.

Who may change one of these documents is in the code rather than in a persona.
The Lead Product Manager owns the brief and the goals, the architect owns the designs,
specifications, and decision records, and the development manager owns no
document at all. Creating, amending, superseding, and retiring an artifact each
refuse a role that does not own the kind, the way the invariants already do,
and that is the path a document [written from a
conversation](#writing-a-document-from-a-conversation) takes. What runs on every
load is the other half: a document
whose header records a change by a role that does not own it is reported,
naming the file and the entries that crossed, until the owner's next write
records the owner on its `changed` line. It is reported rather than refused
because losing the document would leave one that could neither load nor be
corrected. None of it constrains you: the boundary is between
agent roles, and you direct any of them.

A role that meets that boundary is not left with nothing to say. It proposes the
change instead, the proposal reaches the owner and you, and only a decision on it
is ever recorded — see [what agents propose changing, and who
decides](guides/reporting/what-agents-report.md#what-agents-propose-changing-and-who-decides).

A revision's reason is also read back to the tracker, in one narrow way. A work
item a role's conversation carries — admitted with `executor:
conversation:architect`, say — is closed by the harness when a document that
role owns records a revision, by that role, whose reason *opens* with the
item's identifier: `yoyodyne-ifd.330 - side conversations designed`. A reason
that mentions an item further in is about something else and closes nothing.
Where the item's text names documents that role owns, by path or identifier,
it closes only once each of them has such a revision; one in a document it does
not name is noted on the item and leaves it open. A parked item is left open
whatever is revised, until the Lead Product Manager closes, retires or releases
it. So when the revision is the
landing of a tracked item, write the identifier first, in each document the
item names, and when it is not, do not. [How work flows](guides/work/choosing-the-work.md#work-a-conversation-carries)
says what the close records and how it is undone: reopening the item with a
note, which holds because the item carries the revision it was closed on and
is not closed on it again.

The chain that identity makes expressible is then checked, every time the
artifacts are loaded: a `supports` entry naming an id no artifact answers to is
reported with both ends named, and an artifact that nothing connects back to the
brief is reported as an orphan. Neither refuses the document — a broken
relationship is a name to correct, not a reason to lose what somebody wrote. The
brief is the root and a decision record is not downstream of intent, so neither
is asked to support anything. The
[configuration guide](guides/configuration/goals.md#traceability-references-and-orphans)
is the reference for the schema, the fields, and what is reported.

### Where a defect in one of these documents fails

Reported everywhere and refused nowhere leaves one question: what actually goes
red when you leave one of these documents malformed. The answer is one command,
and it is the one you run:

```sh
./bin/yoyo artifact check
```

`--intent <dir>` reads the governed documents from that checkout of the
companion intent repository instead of the configured one, and
`yoyo goals check [--intent <dir>]` does the same for the goals alone: it exits 1
when a goals document could not be read, a goal is not linked to the brief, or a
goal is not written on one line. A landing into the companion intent repository
runs both ([the companion intent repository's checks](guides/configuration/runs.md#the-companion-intent-repositorys-checks)).

It reads every governed document — the artifacts, the goals stated in them, the
invariants, the index at the door of each home, and the Markdown links written in
any file a developer's change may not touch — and exits non-zero on a defect in
any: a goal hard-wrapped across two physical lines, a `supports` entry naming a
document nobody wrote, an artifact reaching no brief, a revision recorded by a
role that does not own the file, an index that has stopped saying what is filed
there, a link that resolves to nothing. Each one is named with the role that owns
the home it is in and the command that reaches that role: a defect under the
designs or the decision records is the architect's, and one under the
specifications or the goals is the Lead Product Manager's.

A broken link written anywhere else in the repository is not this command's. It
is a developer's to fix and it fails in the check that found it, which is the
same rule the whole arrangement runs on: whether the change in hand may edit the
file the defect is written in decides whose it is.

There is one exception. A link in a governed document that names a file or
folder the change in hand moved or deleted fails that change, in `make test`,
even though the change may not edit the document. What counts as moved by the
change is a path that was there at the commit it starts from, its merge base
with `origin/main`. A document written through a role's conversation has its
links checked before it is filed, so such a link was broken afterwards by the
move or deletion, and only that change can stop it landing with the link left
behind: it puts the file back, and the move lands once the document's owner has
pointed the link at the new place. A link to a file an earlier change already
moved is not the change in hand's doing, and is reported to the owner as before,
so one that reached main does not stop every later change. A link there whose
fragment names a heading its file does not carry is still the owner's alone.

**Nothing else goes red on what you wrote, and that is deliberate.** These
documents live in directories every developer's change is refused in, so a
malformed one used to stop every run in the project over a file no developer
could open, with the only route out an amendment proposal made while every run
stayed red. There are two exceptions. One is the link to a file the change moved
or deleted, above, which fails that change rather than anybody editing the
document. The other is a document the harness cannot read
at all — frontmatter its loader refuses — which Yoyodyne's own build still fails
on, because the same failure is what a loader change that stopped reading the
documents looks like. The checks a run makes still read these documents and still report
what they find in full — instead of failing, they report it with the owning role
and the route, and Yoyodyne's own `make test` prints those reports after its
suite, since `go test` hides what a passing test wrote. This command is where
the same defect fails, run by whoever can put it right.

The index each home carries is meant to say this at the door, and the generator
that writes one now does. The committed indexes may not: an index that already
answers its three questions is left exactly as it is, by `yoyo setup` as by
`init`, so the sentence reaches an existing door only when its owner adds it.

### The index at the door of each home

`yoyo init` puts a `README.md` at the door of every artifact home — the
specifications directory and the goals under it, the designs, the decision
records, and the invariants — saying three things about that directory: what is
filed there, which agent owns it, and whether you may edit one of its documents
by hand. The answers are the ones the harness already enforces rather than a
policy the file invents: a role that is not the owner proposes an amendment,
your own edit is reported rather than refused, and what a change leaves stale
downstream is what `yoyo stale` reports. An index states no intent, so the Lead
Product Manager reads it under a heading of its own and never counts it as a
specification. An index that is already there is left exactly as it is,
`--force` included, because it is your prose rather than something `init`
generated. [`yoyo doctor`](guides/setting-up.md#checking-the-installation) reports one
that is missing or has stopped answering, and `yoyo setup` offers to write it,
which is how a project configured before these existed gets them.

## Writing a document from a conversation

A document the owning role drafted used to reach the repository by hand: fenced
Markdown in a reply, your approval in prose, and then you or an agent of yours
working out the path, writing the frontmatter, and committing it. The drafted
content was rarely the part that went wrong — the transcription was.

So a document is written the way work is proposed. Ask the Lead Product Manager
for the goals or the architect for a design, and what comes back is prose you
read plus a typed action carrying the document. The harness checks ownership
and the document's home before confirming anything.

With an automatic policy, such as `approvals.designs: automatic`, the harness
confirms the saved document without asking you. It records `by: harness` and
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
[the document checks](guides/configuration/runs.md#the-document-checks). The record of the
checks that passed names the list they ran, and the promotion refuses them if
that list has changed since. The run's record says it was chosen by the owning
conversation, naming the conversation, the document, and the turn it was
written in.

That needs `approvals.integration: automatic` too, because a reviewed run lands
only where the project integrates automatically. Where it is `human`, nothing
is confirmed by policy and you are asked as below, whatever the document's own
policy says. A project that keeps its documents in a
[companion intent repository](guides/configuration/finding-the-configuration.md#keeping-the-intent-outside-the-repository-too)
has no reviewed run into that repository yet, so a document its automatic
policy confirms is held rather than landed: it stays confirmed and saved, the
owning role is told once what holds it, and it is tried again at each later
message. A document you landed by hand is found on that repository's target
branch at the next message and its place is given back; `/landed <document>
<commit>` records one the harness cannot find there by the commit you name, and
`/drop <document> <reason>` stops offering one. It is not put to you; what
your policy puts to you anyway is, and your confirmation writes it into that
repository's checkout. A document confirmed while integration was automatic, whose run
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
recurring pass's message counts — the harness checks its links again, against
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
while fewer than eight are waiting: when several holds lift at once, the rest
stay held, the role is told why, and they are sent as the waiting ones settle. A recurring pass's record says
an item whose finished document is held is *held for sending*, not ruled; see
[the status line for recurring passes](operations.md#where-the-harness-stands-the-four-lines).

This also applies to documents already waiting in a conversation's store:
when that conversation resumes, the harness uses their saved identities and
content before asking the role to write anything else. Confirmation and the
complete candidate are saved before the run starts, so a restart continues
the same run rather than losing the document or landing it twice.

Each role keeps one waiting revision per document, and at most eight waiting
documents. A ninth is not refused: the harness keeps it, counted with the held
documents among the four it keeps apart, tells the role it is kept and does not
need writing again, and sends it at the first message after one of the eight is
settled. Only a document beyond both limits is refused, with that reason, and
nothing is recorded. A new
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
  the merge queue, naming the queue entry and the pull request.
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
reason names first ("yoyodyne-ifd.433.11: ..."), or, where it names none, an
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

A policy that is not automatic retains operator confirmation. A document of
the product's intent — anything governed by `approvals.brief` or
`approvals.goals`, which takes in the non-goals, the operating rules, and every
document filed in the specifications directory — answers to neither setting.
A creation or revision of one that the Lead Product Manager recorded as
`intent: consistent`, with the directing work item opening the reason, is not
put to you: it is recorded as approved by her, naming her and that item, and
lands through a reviewed run as a confirmed document does — left on its branch
for you to merge where `approvals.integration` is not `automatic`, as every
change there is. Any other creation or revision of one is put to you, however
those settings are set, and so is a new goals document or brief, or a revision
of either that adds or removes a goal or was not approved as it stood before
it, whatever it is marked.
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
limit remains eight waiting documents, with up to four more kept until there is
room; a refusal confirms none of them.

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
who wrote it, and why it is held. She decides it with the `held_document` action
in her conversation: `release` starts one reviewed run of that revision, at the
writer's next message, and `decline` sends nothing. The decision and its reason
are recorded on the revision, and the writer is told at their next turn. If the
released run is returned, the next revision is held again. You are not asked, and
`approve` and `decline` are refused on a held revision. Her decision is refused,
with nothing recorded, while the writer's conversation is in the middle of a
turn, and she makes it again later. A new revision replaces the one held and is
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
runs, because no run judged the document. A retry the development manager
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

## Goals, and what work serves them

The last link of the chain is the goal a work item names, and that link is
closed by reading the goals out of the goals artifacts themselves: every entry
under a goals document's `Goals` heading is a goal work can be attributed to.

Each goal carries a stable identity, and that identity is what an attribution
resolves by. It is written in square brackets at the start of the entry:

```markdown
- [traceable-chain] Maintain a traceable chain from the product brief through goals, designs, work, code changes, and verification.
  *Supports: every change traces to intent somebody approved.*
```

The identifier is assigned once, never reused, and unchanged by every re-wording
of the sentence beside it. The words are what you read and what a work item
displays; they are not what the match depends on, so amending a goal is editing
a sentence rather than renaming a thing — no item attributed by identity is
orphaned, and no admission naming that identity is refused. That was not true until
yoyodyne-ifd.344: attribution matched on the exact prose, and three amendments
in three weeks orphaned items or refused admissions, the last of them found
because four admissions failed at intake in front of the operator.

A goal stating no identifier is matched on its words alone, which is the older
arrangement and the one a re-wording breaks. `yoyo goals list` says which goals
those are, and `yoyo goals attribution` says which work items still match that
way.

One thing identity does not reach: an admission that quotes a goal's *earlier*
wording and carries no identifier still resolves against nothing, because the
words are the whole of what it gave. What closes that is naming the goal by its
identity, which is what the roles are asked for and what the harness records on
the item.

```sh
./bin/yoyo goals list          # the goals work can be attributed to, their identities, and where each is stated
./bin/yoyo goals attribution   # what each work item the tracker holds says it is for
./bin/yoyo goals witness       # witness the goals already recorded on work items
./bin/yoyo goals reattribute   # move an attribution off the wording and onto the goal's identity
./bin/yoyo goals origins       # record who asked for work admitted before admissions recorded it, from its notes
./bin/yoyo goals guard         # refuse wholesale notes replacement or a status set with no note
```

No command there decides what a piece of work is for, for the same reason no
command writes an artifact's content: that judgement is a product one, made by the Lead Product
Manager in the conversation where you can see it. What the harness owns is
resolving the claim. Three of those commands do write — `witness`,
`reattribute`, and `origins` — and none writes a judgement: the first two record
the goal an item already names, one into the tracker's metadata and one by the
goal's identity, and `origins` copies where an item's notes say it came from
into the tracker's metadata. An item that names no goal at all and one that names a
goal your goals do not state are reported apart and treated differently, because
they are not the same thing to do: the first predates the check, is somebody's
to attribute, and never stops the work running; the second is a claim that is
wrong, and it is what `yoyo goals attribution` exits non-zero for.

There is a third way to record no goal, and it is reported apart from both.
`yoyo` only ever appends to an item's notes, but anything else with the tracker's
command line can replace them, and a replacement that does not carry the goal
forward destroys it — which has happened twice, to six items at once and then to
twelve more, and read afterwards exactly like work admitted before the check
existed. So every write
that puts a goal into an item's notes also records that goal in the tracker's
metadata, where replacing the notes cannot reach it. An item carrying that
witness and no goal has lost one rather than never had one: it is reported as
`lost`, it exits non-zero, and the words it lost are quoted so putting them back
is a restoration rather than a fresh judgement about what the work is for. The
notes stay the record — what an item serves is resolved from them and never from
the copy, because a loss the report answered out of metadata would read as intact
while the item stayed empty.

The witness covers a goal from the moment it is written and no earlier, so an
attribution made before it existed is protected by nothing. `yoyo goals witness`
sweeps that up: it records, on every work item whose notes already state a goal
and which carries no witness, the goal those notes state. It decides nothing —
the statement is the item's own — and it is worth running once over an existing
backlog. It walks every status the tracker holds rather than the queue, because
the command that destroys an attribution reaches a claimed or closed item just
as easily, and most of the losses on record were on items that had closed.

`yoyo goals reattribute` is the same kind of sweep for the same kind of gap, on
the other side of it: an attribution recorded before goals carried identities
names the words, and the words are what the next amendment changes. It resolves
what each item recorded against the goals as they now stand and appends the same
goal named by its identity, so nothing about what the work is for is decided —
the goal is the one the item already named. An item whose recorded goal resolves
to nothing, or whose goal carries no identity yet, is reported and left exactly
as it was rather than guessed at, and the command exits non-zero while any item
is left behind. `--dry-run` reports what it would do and writes nothing, which
is worth reading before a run over a live backlog.

The witness is what survives a loss; `yoyo goals guard` stops the write that
causes one. It reads a tool call an agent session is about to make and
refuses a shell command running `bd update <id> --notes`, which is where every
recorded loss came from. It refuses every recognized replacement, even one
carrying a `Goal served:` line. An item's notes are append-only: preserve every
earlier note and add a correction with `--append-notes`. It decides from the
command line alone and never reads the item, which is what keeps it from waiting
on a locked tracker in front of every command an agent runs. The same guard refuses
`bd update <id> --status=...` with no `--append-notes` on the same command: a
status set with no note saying what moved it is the other silent rewrite, and on
2026-09-18 it moved four items backwards — two closed on confirmed merges, two
escalated to a person — with nothing on any of them saying so
(`docs/history/diagnoses/yoyodyne-ifd-392-status-rewrites-by-the-carry-out-queue.md`).
The direction of a move is not readable from the command line, so a note is asked
for on every status set there; `--claim` is not a status set and passes. The
harness's own writers already carry the account on the same invocation, so the
rule costs them nothing. The harness gives the
guard to every developer run it makes on the Claude Code backend, which is where
the hook is passed; an interactive session in your own repository gets it by
wiring the same command as a `PreToolUse` hook on `Bash` in
`.claude/settings.json`:

```json
{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"yoyo goals guard"}]}]}}
```

The audit reads as far as the sweep does. `yoyo goals attribution` walks every
status the tracker holds — `open`, `in_progress`, `blocked`, and `closed` —
because nine of the twelve recorded losses were on closed items, and an audit
that could not see them reported nothing about any of them: that blindness is why
the intact counter-example was missed and the same destruction was diagnosed
wrong twice. `--scope=queue` reads `open` and `blocked` alone, which is the
narrower question of what the work still waiting traces to. Either way, the
report opens with the statuses it read and the ones it did not, so a clean tally
is never mistaken for a slice nobody looked at.

Work that has closed is held to one half of the failure rule. A destroyed
attribution fails there like anywhere else — the record was written over, the
witness holds the words, and putting them back is something somebody can do. An
item naming a goal no goals document states is counted and named on closed work
and does not fail: it named what the goals stated when it was admitted, and a
goal reworded after it closed is what [`yoyo stale`](guides/configuration/goals.md#what-a-change-upstream-leaves-stale)
reports rather than a claim anybody can now correct.

The two halves of the protection are not interchangeable, and neither of them
covers everything. The guard covers the sessions it is wired into and says
nothing about a command typed anywhere else; it is also passed to the provider
rather than enforced by the harness, so a session where the hook does not fire
runs the command exactly as it did before and nothing reports that it did. The
witness is what survives a write the guard did not see: it keeps the words on
every item the sweep walked, so the audit can say an attribution was destroyed
and quote what it was.

A goals document nobody can read goals out of — one with no `Goals` heading, or
with nothing stated under it — is named on stderr rather than quietly shrinking
the set work may be attributed to, and a repository with no active goals is
told that nothing was checked rather than having its queue reported as
unattributed.

The link the other way is read too. A goals document's frontmatter says the
document serves the brief; it says nothing about which of the brief's goals any
one entry in it reaches, and that is the link a goal states in an emphasized
`*Supports: ...*` line directly under it — indented with the entry and with no
blank line between, or the trailer is not read as part of the goal. `yoyo
goals list` resolves each one against the
goals the brief itself states — named by the claim each opens with — and prints
it beside the goal. A goal that names nothing upstream, and one naming a brief
goal the brief does not state, are reported on stderr; a brief that states no
goals at all is reported once, naming the brief, rather than against every goal
below it. Nothing is refused over a broken link: the goal is still what the
document states and work naming it still resolves, because what is wrong is the
chain above it rather than the goal.

The listing itself is laid out to be read: one goal to an entry, a blank line
between entries, and where the goal is stated indented under it. On a terminal
the statement is bold and the lines about it italic, and that emphasis is an
addition and never the meaning — the same discipline everything else the harness
dresses holds to. What separates two goals is the blank line, what says a line is
about the goal above it is the indent and its label, and what says a goal is no
longer active is said in words, so a listing piped to a file, read with
`NO_COLOR` set, or shown on a terminal that says it is dumb says exactly what it
says dressed. `--json` carries none of it. The listing closes with a line naming
what these goals sit underneath — the goals the product brief states, and the
file to open for them — because read on its own it stops one link short of where
the chain begins.

A goal hard-wrapped across physical lines is reported on stderr the same way,
and is likewise not refused. The statement is rejoined and work naming it still
resolves — recording only the first line was a silent truncation that corrupted
every wrapped goal at once, and rejoining is what closed it. What the report says
is that the rejoining is a reading of the file rather than something the file
states: an indent, or a wrapped line that reads as the `Supports:` trailer,
changes the recorded goal without changing a word of it, and a goal written on
one line cannot be changed that way.

## What a document covers

A design, specification, or decision that describes code names it in two header
fields beside the others:

```yaml
covers:
    - internal/publish
    - internal/orchestrator/queue.go
checked_at: 105530dcb8a4c1e1f0e2b3c4d5e6f708192a3b4c
```

`covers` lists repository paths, each a file, a folder, or a pattern, written
relative to the repository's root with no trailing slash; a folder covers
everything under it, and at most 50 paths of at most 512 bytes each are
recorded. A pattern is a folder followed by a file name holding `*`, such as
`internal/orchestrator/mergequeue*.go`, and covers the files directly in that
folder whose names match it, as Go's `path.Match` matches, and nothing in the
folders below. Only the file name may hold pattern characters, and a write
naming a pattern that matches no file is refused. Where two part descriptions
both cover a file, the more specific entry decides which one covers it: a file
beats a pattern, a pattern beats a folder, and a deeper folder beats a
shallower one. The same reading decides it in `yoyo document covers`, in the
check made after a landing, and in the documents handed to a run, so each names
the same part. `checked_at`
is the full id of the commit on the target branch the document was last checked
against, and is recorded only beside `covers`. A document that describes no
code, such as a decision about process, leaves both out. The brief, the goals, the non-goals, and the operating rules describe no
code, and one that names `covers` is refused. An invariant keeps its own header,
and the paths under its `scope` are read as what it covers.

A document that describes code may also say how much of it is built, in a
`built` field: `proposed`, `partly built`, or `built`. It may be left out, and
a value other than those three, or `built` on one of the documents that
describe no code, is refused. A document that is only history carries no value
saying so: it moves to the history folder instead.

Nobody types either field into a document the harness writes. A role writing
a document gives `covers` with the write, beside `title` and `supports`:
`"covers":["internal/publish"]`. A revision that leaves `covers` out keeps
what the document already covers, and `"covers":[]` removes it, and its
`checked_at` with it. `checked_at` is set by the run that publishes the
document, as it builds the document's commit, to the target branch commit that
run started from; until then a written document covers its code with no
`checked_at`, and is listed as never checked. If a change to the covered code
lands while that run is going, the document shows as behind it, which is the
safe way to be wrong. A person editing a document by hand may set both, and
they are held to the same rules.

A header written the wrong way is refused when the document is loaded, naming
the field: a path outside the repository, too long, or not in its plainest
spelling, more than 50 paths, a commit id that is not a full one, or
`checked_at` without `covers`. Whether each
path exists, and whether the commit is on the target branch, needs the
repository, so `yoyo artifact check` asks Git and fails on either, naming the
path or the commit. The same reading runs under `make test`, where a path the
change in hand removed is escalated to the document's owner rather than failing
the change, as every other finding in a governed document is.

Three commands answer from these headers and the target branch's history alone.
None asks a provider anything or changes anything (`yoyo document update`
writes a revision, and is described with the scheduled pass below):

- `yoyo document covers <path>` lists the documents covering a file or folder,
  the most specific first: one naming the file itself, then one whose pattern
  matches it, then one naming its folder. Of the part descriptions it lists
  only the one whose entry is most specific, since that is the part that covers
  the file.
  Under each it names the document's parents up to the overview, nearest first,
  or says the document is not placed in the tree yet
  ([the document tree check](#the-document-tree-check)).
- `yoyo document uncovered` lists the code files, outside the document homes,
  that no part description covers. The code is every tracked file there, or,
  where `product.code_folders` names folders or files, only those
  ([the configuration guide](guides/configuration/artifacts.md#where-the-code-is)). Only part descriptions count, because a
  design covering a folder says how a feature was meant to be built rather than
  how its part works now ([part descriptions](#part-descriptions)).
- `yoyo document behind` lists the documents due and how many are
  **current**. A document is **needs update** where the last check found it
  untrue, and **needs review** where the last check could not tell, where a
  commit after its last check changed code it covers, or where it was never
  checked, with how many days late it is. Code no part description covers is
  due a part description, so it closes by counting those code files, which
  `yoyo document uncovered` names.
- `yoyo document due` lists the documents due in the order the scheduled pass
  takes them, needs update first and then needs review, the longest waiting
  first in each, except that a document due only because its header does not
  say whether it is built comes after every other document due for review,
  with what each one's last check found, and closes with the
  week's budget for document upkeep. While epic mode is on it marks each
  document no open epic covers, by the same test the scheduled pass applies, as
  **held until epic mode ends**, in the words the Design Documents page uses,
  and says under it how it is released: you run
  `yoyo document update <name>`, or an epic covering its code is named or
  extended. A held document stays on the list and the scheduled pass does not
  settle it until then; the list closes by counting how many can be worked now
  and how many are held.

Each takes `--json`. For a project run by hand, with no supervisor making the
checks, `yoyo document check <id>` makes the quick check of that one document
against the target branch as it stands now and does nothing else: it hands the
lightest model the document and the change to the code it covers since its
last check, or that code whole where it was never checked, records the answer
in the record of document checks as a person's check, and spends against the
week's budget, refusing once that is spent. Epic mode never refuses it, because
it is your own command rather than something the harness starts.
`yoyo document update <document>` writes a revision of one document
([the scheduled document pass](#the-scheduled-document-pass-and-the-weekly-budget)). The dashboard's Design Documents page lists the same
states and the same count of code with no part description
([the operations guide](operations.md#the-design-documents-page)), and
`yoyo status` says in one line how many documents need an update and how many
a review, which has waited longest, while epic mode is on how many of them can
be worked now and how many are held until epic mode ends, and how many code
files no part description covers.

### The quick check after each landing

When a change lands on the target branch, the supervisor checks each document
covering a path it changed. It hands one session on the lightest model of the
architect's provider (`execution.model_kinds`) the document whole and the
change to the code it covers, with no tools, and the session answers **still
true**, **untrue**, or **cannot tell**, with at most three sentences saying
why. The check runs after the landing and nothing waits on it. A landing that
changes only documents is not checked against the code, nor is a document
against the landing that revised it; a document a landing changed is asked
instead whether it contradicts the documents above and below it, as the next
section says. A document over 64 KiB is checked section by section: it is
cut at its headings into at most four parts of at most 64 KiB each, and each
part is one session handed that part and the same change, told which part it
holds. The document is still true only where every part is; one untrue part
makes it untrue, naming the part, and the parts after it are not asked; any
other part that cannot tell, or was not asked, makes it cannot tell. Each part
counts as one check against the limits below, and a document whose parts the
landing's remaining checks cannot all cover is not begun. A document with one
section over 64 KiB, one that needs more than four parts, or a change to its
code over 32 KiB, is recorded as cannot tell and nothing is sent. Once the week's budget for
document upkeep is spent no check is made. One landing makes at most 12
checks, and the supervisor checks at most the last five landings it finds at
one look; a provider with no lightest model makes none. While epic mode is on,
a document is checked only where it is inside an open epic, by the same test a
document written then is held to: it answers an open epic or a member of one,
by the work item its latest revision's reason names first, or it covers code
such a member touches. Which change landed does not matter. Where the open
epics cannot be read, no document is checked. A document a landing
was not checked against is simply behind the code, and listed as needs review;
when epic mode ends, the checks it skipped are not made up all at once.

Each answer is added to the record of document checks, one line per check in
`document-checks/` under the product's state folder; nothing in the repository
changes. The last check of a document is the later of its header's
`checked_at` and the record: still true moves it to that landing, so the
landing no longer counts as behind. A check older than the document's latest
revision says nothing about it. What each check cost is in the cost log under
the phase `document-upkeep`, named by the check, and counts in every total of
that log.

### Contradictions between a document and the documents above and below it

When a landing changes a document that has a parent or children in the
document tree, the supervisor asks one more question on the same lightest
model, before any check against the code: does this document contradict any
document above it (its parent, its parent's parent, and so on), and does any
document directly below it contradict it? The session is handed the landed
document, those above it and those directly below it, with no tools, and names
each contradiction with the two passages. A landing of documents alone is
asked this too. A document over 64 KiB, or one past 256 KiB of documents in
all, is left out of the question and so out of what it settles, and the
answer says which were left out.

A contradiction marks the lower of the two documents as **needs update** on
the record of document checks, quoting both passages and naming the commit
they were read at; where the overview and a product document (the brief, the
goals, the non-goals or the operating rules) disagree, the overview is the
one marked. It is a finding on the same record, not a new list of waiting
work, and nothing refuses a change or a landing for it. It stands until the
marked document is revised, or until a later question about the same two
documents finds they no longer contradict. A reply that cannot be read
settles nothing. Each question counts as one check against the landing's
limit of 12 and spends from the week's budget like any other check; its line
on the record is written at a version of its own, so a build from before the
question skips it.

The count is shown in every place a document's standing is shown: one line at
the top of every role's turn, naming those covering code and what each
contradicts, and, while epic mode is on, marking each that no open epic covers
as held until epic mode ends and counting how many are; under each covering document in a developer run's briefing,
quoting both passages; on `yoyo status`'s documents due line; beside the
number due on the dashboard's main page; and on the Design Documents page,
in its summary and beside each document.

### The scheduled document pass and the weekly budget

Once a day the supervisor takes the documents due, needs update first and then
needs review, the longest waiting first in each, and settles each one against
the code as the target branch holds it. A document due for review only because
its header does not say whether it is built comes after every document due for
review for any other reason, such as commits to the code it covers, and those
go oldest last change first, so the many documents that lack the value never
take the week's budget from documents whose code changed. Each is one session on the cheaper
model of the architect's provider (`execution.model_kinds`), never the
strongest, handed the document whole and the change to the code it covers
since its last check (the landing a check found it untrue or could not tell
after included), or that code whole where it was never checked, with no tools.
It answers like the quick check: **still true** clears the document from the
list, **untrue** leaves it at needs update with what is wrong, and **cannot
tell** leaves it at needs review. The answer is added to the record of
document checks, marked as the scheduled pass's, and its cost to the cost log
under `document-upkeep`. A document over 64 KiB is settled section by section,
as the quick check does it, each part one of the pass's sessions; `yoyo
document check` does the same. A document that covers no code, one whose
change since its last check is over 64 KiB, one too large to cut into four
parts of 64 KiB, and one already settled by the pass with nothing it covers
changed since, are left for the architect and not asked again.

For a document whose header does not say whether it is built, the session is
also asked how much of it the code does: `proposed`, `partly built` or `built`.
Where it finds the document still true and gives a value, the value is kept
with the check in the record of document checks, no revision is written, and
the weekly header landing below writes it into the header. Where it finds the
document untrue, the writing turn is told to set `built` in the revision it
writes, and a writing turn that finds the document still true after all may
give the value on a line beginning `Built:`, which is kept the same way.

A document found untrue is then revised in a conversation of the architect's
own kept for document upkeep, beside her ordinary one. A document whose latest
answer is untrue, with nothing it covers changed since, goes straight there
with no further quick check. So does a document found to contradict another
document in the document tree, whether or not it covers code, with no writing
turn taken on it since the contradiction was found: a check against the code
says nothing about the contradiction, so the turn is handed both passages as
what was found wrong, and once it has been taken the document waits for its
revision to land, which ends the contradiction. Each document is one turn of that conversation,
started in a fresh provider session, on the same cheaper model, handed the
document whole, what was found wrong, and the change to its code; a document
over 64 KiB is not handed to a turn, and stays at needs update for the
architect. It has no
tools; it may ask to read repository paths, as the architect's conversation
does. It writes through the ordinary document block, so the revision gets the
same word and link checks, confirmation under `approvals.designs`, and
reviewed run as anything the architect writes, recorded under the architect
with the upkeep conversation named. One document is written in a turn; a second
is refused and stays due. A turn may instead find the document still true,
which clears it, or write nothing and say what it found, which leaves it at
needs update for the architect. What the turn came to is added to the record
of document checks, so the document is not written again until its revision
lands or the code it covers changes; a turn that failed or was stopped by a
restart leaves it due. The revision counts as landed once a landing changes
the document's own file after the commit the turn read; from then on the
document is no longer listed as waiting for it, and stands by its header and
whatever has changed in its code since. Its cost is charged under `document-upkeep` to the
upkeep conversation.

The upkeep conversation has its own places for waiting documents, eight as
every conversation has, and its own count of returned runs, so it never takes
the architect's places or holds her ordinary conversation. When all eight are
taken, the pass writes nothing more, stops for the day, and leaves the
documents due listed; `yoyo status` says so under the documents due line.

One pass checks or writes at most 20 documents. While epic mode is on it
settles and writes only the documents due inside an open epic, judged as the
quick check judges them; the rest stay on the list, and the supervisor's log
says how many it left. Each turn it starts is told what keeps its document
inside. If epic mode still refuses the revision that turn writes, the document
stays at needs update with the refusal recorded as what was found, gets no other
turn until the code it covers changes, and the architect is sent one report at
warning naming the document, the epic or member it was chosen for and the
refusal's words, because the pass chose the document by the same test the
refusal applies, so the refusal is a fault in that choosing. When it last ran is read from the record, so a restart does not
run it again within the day once it has settled anything.

`yoyo document update <document>`, naming a document by id or path, takes one
turn of the same upkeep conversation on that document, through the same route
and within the same weekly budget, and is recorded the same way. It refuses,
saying why, when the budget is spent, when the upkeep conversation has no place
left, or when a revision of the document already waits there. Epic mode never
refuses it, because it is your own command rather than something the harness
starts: while epic mode is on it writes a document inside none of the open
epics too, and the revision it writes is sent down the ordinary route without
being kept waiting for the epics. A role's write of the same document, and the
scheduled pass, are still held to the open epics.

The quick checks, `yoyo document check`, the pass and its writing turns, and
`yoyo document update` share one weekly budget, by provider reported
cost: `documents.upkeep_weekly_budget` in dollars
([configuration](guides/configuration/artifacts.md#documentsupkeep_weekly_budget)), or, left
unset, a tenth of the previous week's known provider spend, and no limit in a
project's first recorded week. The week is the one the weekly cost figures
count, Monday to Sunday in Pacific time. The pass starts a document only where
what is left covers the larger of that document's last upkeep cost and one
dollar. `yoyo status` says the budget under the documents due line: what is
left and where the limit comes from, or, once it is spent, that the documents
due wait until the next week begins, and when.

### The weekly header landing

The first scheduled pass of each week that finds anything to change makes one
landing that brings document headers up to date, and changes three things and
nothing else:

- `checked_at`, in the header of every document whose latest check in the
  record found it still true at a later commit on the target branch than its
  header names, made after its last revision, moves to the commit the check
  was made at; a header that records no `checked_at` keeps none;
- `built` is written into a header that has none, where that check recorded
  the value an upkeep turn gave (above), under `checked_at`;
- the `Part of` line under a document's title is written afresh where it no
  longer matches the chain of parents, as when a document was placed under a
  part description before that part was placed itself, so its owner does not
  have to write it again. No revision is recorded for it.

An invariant is left as it is.
The landing is the harness's own run: no role wrote it, no conversation holds
it, nothing is confirmed, and no document's revision log gains an entry. It
holds one of the document landings (`execution.document_landings`) and never a
developer seat, runs the declared document checks, and is reviewed
independently. Before any check runs, the harness refuses it where any file
differs from the target's copy in more than those three changes named for it,
including any change to a `built` line already there, or where it changes a
file it names no move for, and its reviewer, and the merge queue's reviewer of
its candidate, are told to refuse the same. In the merge queue it
is a document, so it never starts ahead of code already waiting.

What became of it is added to the record of document checks: that it started,
with its moves; once it lands, each file with the commit its `checked_at` moved
to, the `built` value written and the `Part of` chain written; or that it was handed back, with why, in which case every header stays as
it was and the next week's first pass works its moves out afresh. A week with
nothing to move is recorded as such, so the landing is made at most once a
week. A landing waiting for a free document landing records nothing and is
tried again at the next day's pass, and a run left unfinished by a restart is
continued, or ended, at the next pass. While epic mode is on it moves only the
headers of documents inside an open epic, as the pass settles only those. It is
not made where the project keeps its documents in a companion intent
repository, or where the project does not integrate automatically.

The first list starts from the review of every design against the code
(yoyodyne-ifd.437.84): each design its summary's verdict table calls partly
stale or mostly a plan is **needs update**, each it calls current is
**current**, and every other design is **needs review**, until it is revised
or checked.

## Part descriptions

A part description is a short account of how one part of the product works
now, for a developer or reviewer about to change it. Where a design says why
something was built and what was rejected, a part description says what is true
today. It is a document of the kind `part`, filed in `docs/parts`, and owned by
the architect, who writes one through the same write action as her designs and
decides what it covers. It traces to the code it covers rather than to a goal,
so it need not name anything under `supports`.

Below its header it has these six sections, in this order, each a heading at
any level; other headings may stand between them:

1. What the part does
2. Rules that must hold
3. What it connects to
4. Where its code is
5. How to test it
6. Known traps

It is at most 16 KiB below its header; a part that cannot be described within
that is split into two parts. One missing a section, with its sections out of
order, or over the limit is refused when the documents are loaded, naming what
is wrong, so `yoyo artifact check` and `make test` fail on it, and the write
action refuses it before anything lands.

A developer whose change makes a part description untrue corrects it in that
same change, and the reviewer judges the correction with the rest of the
change. The developer may correct what the part does, what it connects to,
where its code is, how to test it, and its known traps. The section on rules
that must hold records design decisions: a developer leaves it alone and
proposes the correction to the architect, and a change to it, or to the
header beyond dropping from `covers` a path the change removes, is a major
finding for the reviewer. Because `docs/parts` is a folder a developer's change
may touch, a part description the change leaves broken fails that change's
`make test` rather than being sent to the architect.

Every run is handed the documents covering the code its item touches, and no
others, part descriptions first, then guides, and then the designs nearest
that code, under a heading saying what they are; any that does not fit is
named as left out.
Before a run has a change, the code its item touches is the paths its text
names and the code covered by the documents it names, by path or by an id of
more than one word, which is how the document answering an item is found. The
reviewer is handed the documents covering the paths the change touches, read
at the change's base. Invariants are not among them, because every run is
handed those already.

## Guides

A guide is a document written for a person using or running the product: what
the README sends a reader to for setup, running, recovery, configuration and
reading status. It is a document of the kind `guide`, filed in `docs/guides`
or a folder inside it, and owned by the architect. Its header names the code
it covers, the commit it was last checked against and, optionally, how much of
it is built; it supports nothing, because it describes the product as built
rather than serving a goal, and one that names `supports` is refused.

A guide is read with the other documents: `yoyo document covers` names it for
the code it covers, `yoyo document behind` and `yoyo document due` list it when
it is behind, and the check after each landing asks about one whose covered
code the landing changed. A developer whose
change makes a guide untrue corrects it in that same change, any section of
it, and the reviewer judges the correction with the rest of the change; the
header is left as it stands, except to drop from `covers` a path the change
removes. Runs and the reviewer are handed the guides covering the code a
change touches after the part descriptions and before the designs.

`README.md`, `docs/configuration.md` and `docs/README.md` are not guides and
carry no header. Neither are release notes, experiments, the accounts of past
failures in `docs/history/diagnoses`, examples, or the Slack setup files. A guide
still filed elsewhere is checked for its links only, until it moves into
`docs/guides` with its header.

## The overview

The overview is the one document at the top of the document tree: what the
product is, who it serves, its main goals, and every part in a paragraph or
two, each linking down. It is a document of the kind `overview`, filed at
`docs/overview.md` with the id `overview`, and owned by the architect. A second
document of the kind, or one filed anywhere else, is refused when the
documents are read, and so is a creation filed anywhere else; any other kind of
document at `docs/overview.md` is refused too. It names no parent and covers no
code, because the part descriptions under it are what cover the code.

Its first real version waits for your approval whatever `approvals.designs`
says, once. That is the write creating it, or, where the overview is still the
starting page `yoyo setup` writes, the architect's first revision of that page.
Setup's page is recognised by its header: its `changed` line is still the
creation, with the reason `written by yoyo setup; the architect replaces it
once the brief and goals are approved`. Every revision after the first real
version follows `approvals.designs`, like any document the architect owns: the
overview restates the brief and the goals and adds no intent of its own, so a
revision cannot change what the product is for.

Once the project has an overview, every new document but the overview and an
invariant names its `parent` when it is written, and a creation naming none is
refused there and then, with the reason and the parent its kind usually takes:
the overview for a part description or the brief, the brief for the other
documents of the product's intent, and the part description it is about for a
design, decision, specification or guide. A revision of an older document that
has no parent is not refused, so older documents can be placed one at a time.

## Retiring a document into the history folder

`docs/history` keeps what was true at a time. A document that has stopped
applying is retired rather than revised: its owner writes
`{"action":"retire","id":"artifact-id","reason":"why it stopped applying, and what replaces it"}`
in the same block a revision is written in, with nothing else. The harness
moves the file into `docs/history`, under the folder named after the home it
was filed in (`docs/history/designs`, `docs/history/decisions`,
`docs/history/parts`, `docs/history/guides`, `docs/history/product`), sets its
status to retired, clears its `covers`, its `checked_at` and its `parent`, and
records the reason as its `changed` line. It lands like any other document,
through a reviewed run, as one change that removes the file from its home and
adds it to the history folder; it is confirmed under the approval setting of
the home it was filed in, so retiring a goals document waits on you.

A retired document's id still resolves: an approval, a note or a work item that
names it still finds it. It is never revised or approved again, never handed to
a run, and never asked about after a landing, because it is no longer in force
and covers nothing. Only the folders named after the homes are read as
documents there; accounts of past failures and release notes kept in the
history folder are not. A document in those folders that has not stopped
applying is refused when the documents are read, and nothing new is created
there.

A retire is refused while any Markdown file outside `docs/history` links to the
document, and the refusal names each file, so the owner points them at what
replaces it first. Links inside `docs/history` are not checked, because a file
there is never edited and rightly points at what was there. The overview is
never retired; it is revised. An invariant is retired with
`yoyo invariant retire`, below.

## The document tree check

`make test` holds the documents to one tree under the overview, calling no
model (`internal/doctree`, run over this repository by
`TestThisRepositoryDocumentTreeHolds` in `internal/cli`). The tree is every
document in force outside `docs/history`; invariants, directory indexes and the
history folder sit outside it. It checks that:

- every document but the overview names one parent, and that parent is a
  document in the tree;
- no chain of parents loops, and every document is reached from the overview;
- each parent links to each of its children;
- each document's text below its header is within its level's limit: 12 KB for
  the overview, 16 KB for a part description and the product home, 60 KB for
  everything else;
- a child covers only code inside what its parent covers (the overview's
  children excepted, since it covers nothing);
- no code file is covered by two part descriptions, read by the most specific
  entry: a part naming the file, or a pattern matching it, takes it from a part
  naming its folder, so only two equally specific entries break the rule;
- nothing under `docs/history` was edited or deleted, by any commit since the
  one that created the folder or uncommitted in the checkout;
- each `Part of` line matches its chain of parents.

That every link outside `docs/history` resolves is the link check's, which
`make test` already runs.

While any document has no parent, the tree rules are logged and fail nothing,
so documents are placed one landing at a time. From the landing that places the
last one they fail `make test`, except three that stay reported only: how many
code files no part description covers (every tracked file outside `docs/` but
tests and testdata folders), a `Part of` line that no longer matches, which
the harness mends, and a parent missing its link down to a child, because a new
document and that link land separately and whichever lands first would
otherwise fail. The history rule fails from the start. A checkout made
without its whole history that lacks the commit creating `docs/history`, as a
CI checkout usually is, says it could not tell whether a commit edited a file
there and checks only what is uncommitted; the merge queue's checks run with the
whole history, so they hold the rule on every landing.

`yoyo artifact check` runs the same check for any project, in any language,
since it needs only the documents and Git. It fails on what `make test` fails
on, with one more rule reported only: that no code file is covered by two part
descriptions, because a code change can break it and a document landing failing
over a code change would hold up an unrelated document. Each finding names the
role that owns the document to fix. While a document is still to place it says
how many are left, and everything it found that fails nothing now is listed
after the defects under "the document tree check reports". In a directory Git
cannot read a commit in, the rules that need Git are named as not checked
rather than passed.

`yoyo document tree` prints the tree from the overview down, and
`yoyo document tree <id>` from that document down under its own `Part of` line.
Each line gives the document's built value, its id and kind, its level, its
size against its level's limit and its state (needs update, needs review,
current, or no code to check it against). The documents not placed yet follow,
each with whatever is already placed under it, then any that a missing parent
or a loop keeps from the overview, then what the check finds and how many code
files no part description covers. It spends nothing and takes `--json`.

## What a change upstream leaves stale

Amend a goal and the documents that serve it, and the work admitted under its
old wording, may no longer be right — and until now nothing said so. `yoyo
stale` says it:

```sh
./bin/yoyo stale          # what a change upstream left unanswered downstream
./bin/yoyo stale --json   # machine-readable
```

An artifact is reported when something it traces to upstream — the goal a design
serves, the brief a goal serves, through as many links as the chain runs —
recorded a change after that artifact was itself last revised. An identity
revision — goals given identifiers, no words changed — counts on neither side:
it is not a change anything downstream was built on, and it is not the record
that the document's owner went over one. An admitted work
item is reported when the goals document stating the goal it serves, or anything
upstream of that, changed after the item was admitted. Each one names what
changed, when, under whose authority, and the reason that change recorded, which
is what tells a rewording apart from a reversal of intent. A rewording the Lead
Product Manager recorded as consistent with intent is listed as `reworded,
consistent with intent` rather than as `amended`, so it does not read as an
amendment still waiting on you; it is listed at all because work admitted under
the old wording may still read differently.

Two documents of the product's intent that contradict each other are reported
too, naming both, because every role is handed both as authoritative and would
otherwise settle it by whichever it read last. What is reported is what the
documents' own structure makes readable: two active briefs, one statement one
document states as a goal and another rules out as a non-goal, and one goal
identity two documents give to different goals. Whether two paragraphs of prose
mean opposite things is a reading for you or the owning role, and is not guessed
at.

Nothing is stored to make this true and nothing has to be marked. The documents'
own headers and the tracker's record of when each item was admitted already say
it. A short header keeps the latest amendment on its `amended` or `changed` line
and when the document last said something on its `changed` line, so it reads as
a header listing every revision did; where an upstream document changed more than
once since, the report gives the latest change and names `git log -p` on its
file as where the earlier ones and their reasons are. So any reading reports the
same thing, a document edited by hand counts exactly as one amended through the harness, and there is no second
account of staleness that can drift from the documents it describes. What it
costs is that it clears only where those records say so: an artifact stops being
reported once its owner records a revision later than the change that says
something — the durable record that somebody looked. A revision that only gives a
goals document's goals their identifiers, or only places the document in the
document tree with its text unchanged, does not clear it. A work item carries only its admission time,
so a stale item stays reported until it is closed.

**Stale is not cancelled.** Nothing is stopped, closed, blocked, or reordered,
and `yoyo stale` exits zero whatever it finds. A change to a goal's wording is
frequently not a change to what the work should do, and a harness that failed a
build or cancelled a queue over an edit would teach you not to edit — which
costs more than the divergence this reports. What to do about each of these is
yours to decide, or the owning role's.

A tracker that cannot be read costs the work half of the report and not the
whole of it: the documents still report, and the queue is stated as unread
rather than rendered as one nothing has moved under.

## Architectural invariants

Some constraints outlive the work item that established them: a contract one
change created that later changes must not break. Those live under
`product.invariants` — `docs/decisions/invariants` by default — as one Markdown
file per constraint, named by its id, carrying what must hold, why, what
established it, and a recorded revision history. They belong to the architect,
and it is worth being precise about which half of that is enforced and which is
not. Recording, amending, and retiring one goes through a single code path that
refuses every role but the architect, so `yoyo invariant` and any future
architect agent are bound by it and no other role has an authorized way to write
one. A developer, though, has a shell in its worktree, exactly as it does for
the [pushes and merges the harness never routes through an agent](designs/v1-harness-design.md#what-is-enforced-and-what-is-not):
what stands in the way of it editing an invariant is its contract, which forbids
it and tells it to propose the amendment instead, and the reviewer, which is
told that a change creating, amending, retiring, or editing one is a finding.
The one exception is the run that publishes an invariant the architect wrote in
her own conversation: the harness tells that run's reviewer, from the run's own
record and above everything the change supplied, which file is hers, and the
reviewer judges its wording and form rather than the fact that it changed.
Treat "only the architect changes an invariant" as the authorized path plus a
caught one rather than as something the harness makes impossible.

They exist because a change whose own work is correct can still break something
outside its scope, and they are only worth having if they reach the people doing
the work. The harness selects the ones relevant to a work item and delivers them
into the developer's context and the reviewer's evidence, so nothing depends on
whoever wrote the bead having remembered the constraint. Selection is what keeps
that affordable: an invariant with no declared scope is repository-wide and
reaches every item, and a scoped one is delivered when the evidence names a path
it constrains. The developer's evidence is the work item's own prose; the
reviewer's adds the change itself, so an invariant scoped to code the item never
mentioned still reaches the gate that judges the change that touched it. The
reviewer is told that a change violating a delivered invariant draws a finding
naming it, and that editing one is a finding of its own. The limits are stated
where they apply: the delivered set is never presented as the whole set, an
invariant the harness could not read is named as a gap rather than dropped
silently, and what was delivered is recorded on the work item so an operator can
see afterwards which constraints applied.

The architect submits invariants herself. From her conversation — `yoyo agent
chat architect`, or one of her recurring passes — she writes a new invariant or
an amendment of one as a document of kind `invariant`, in the same block she
writes her designs in, with the constraint's two sections as its body and
`established_by` and `scope` beside it. The harness refuses it from any other
role, holds it to this directory's form, confirms it under `approvals.designs`
or puts it to the operator where that setting is `human`, and publishes it
through its own reviewed run with its checks and an independent review, as it
does her designs and decision records. The file it lands keeps the invariant's
own form: the confirmation is kept on the run's record rather than in the
file, which has no place for one.

The command line is the manual alternative, acting with the architect's
authority and recording that it did, and it is the only way to retire one:

```sh
./bin/yoyo invariant list
./bin/yoyo invariant create \
  --title "One process at a time acts on an in-flight work item" \
  --statement "Every entry into an in-flight run takes the run's exclusive lease first." \
  --rationale "The lease is the only thing keeping two developers off one item." \
  --established-by yoyodyne-ifd.2.7 \
  --scope internal/runstate,internal/orchestrator \
  --reason "extracted from the decision that added the reservation" \
  one-writer-per-item
./bin/yoyo invariant show one-writer-per-item
./bin/yoyo invariant retire --reason "the reservation moved into the store" one-writer-per-item
```

Retirement is explicit and recorded rather than a deletion: the file stays, the
constraint stops being delivered, and the reason it was lifted is readable by
whoever read the invariant last month. A repository with no invariants directory
simply has none, and runs are unaffected.

## Asking all of this at once, before a tag

Each check above answers for one thing. `yoyo conformance` asks the whole set
together, which is what a release is gated on: the artifacts and their
references, the links the documentation makes to itself, the invariants, and
every admitted work item's attribution to a goal — with staleness surveyed
alongside.

```sh
./bin/yoyo conformance          # what the release cut runs before it tags
./bin/yoyo conformance --json   # machine-readable
./bin/yoyo conformance --notes  # the Markdown section a release's notes carry
./bin/yoyo conformance --notes --from-export  # the same, inside a developer run
```

It writes nothing to the checkout or to the tracker — a gate must not be what
changed what it was about to judge — and exits 1 on a divergence, naming every
mismatch the check that found it collected. One record is written outside both:
the run of the workflow itself, under the harness's own state root, so what a
release was gated on can be read back. Nothing prunes those, and one is written
per invocation.

A developer run can open neither the tracker nor that state root, and the
release item's run stamps its notes all the same. `--from-export` is for it:
the admitted work items are read from the tracker's export in the checkout,
`.beads/issues.jsonl`, the goals check's notes say so, and the workflow's record
is kept in a temporary directory removed when the command ends. The harness's
cut never passes it: it reads the tracker, and refuses a stamp whose verdict or
definition its own reading does not match.

Staleness is reported and never refuses, for the reason
[stale is not cancelled](#what-a-change-upstream-leaves-stale); work naming no
goal at all is likewise reported, because that is what work admitted before
attributions were checked looks like. What refuses is a claim that is wrong — a
file in an artifact home that is not an artifact, a reference or link reaching
nothing, an item naming a goal no goals document states or having lost the one it
recorded — and having checked nothing at all, which an unreadable tracker or
unreadable goals amount to.

The order the checks run in is not in the code. It is a
[workflow definition](guides/configuration/goals.md#the-release-readiness-workflow) —
project-owned data selecting actions the harness registered in Go — validated and
compiled whole before a single check runs. A project may write its own; nothing
it writes can make the gate perform anything beyond reading this repository and
the tracker.

[Cutting a release](guides/developing-yoyo/cutting-a-release.md#cutting-a-release) runs this before it
tags, and the passing result is stamped into that tag's notes — through a pull
request of its own, ahead of the tag, since the cut writes nothing to the
default branch — so a published release says what was true of the tree it
names.
