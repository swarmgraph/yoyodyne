---
id: choosing-what-the-factory-works-on
kind: guide
title: Choosing what the factory works on
covers:
    - internal/cli/pause.go
    - internal/cli/teampause.go
    - internal/cli/release.go
    - internal/cli/epic.go
    - internal/runstate/hold.go
    - internal/runstate/intake.go
    - internal/epicscope
    - internal/maystart
    - internal/epicjoin
    - internal/epicwake
    - internal/epicprogress
    - internal/cli/landing.go
    - internal/runstate/landinghold.go
    - internal/readmodel/landingholds.go
checked_at: 41424b1de5396ad14cfec1a19ef4f17ae858f2a0
built: built
parent: epic-mode
status: active
revision: 4
changed:
    action: amended
    by: architect
    at: 2026-12-26T06:10:09.920841Z
    reason: 'Epic mode no longer holds the check of a document against the code it covers: the start decision for that path always answers yes (internal/maystart/maystart.go, documentCheck). The guide said nothing outside the named epics starts. Only that is corrected, with one added paragraph; the rest of the section is unchanged.'
approved:
    policy: approvals.designs
    revision: 4
    by: harness
    at: 2026-12-26T06:10:09.920841Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 89, for document-89.1 under the automatic approval policy
---
# Choosing what the factory works on

Part of: overview > epic-mode

This guide is for someone choosing what the factory works on, by pausing it, by naming the epics it may work on, or by holding landing on one branch. It answers how `yoyo pause` and `yoyo resume` stop and restart everything the harness would spend on a provider, and what a paused run keeps; how the team pause and the narrow hold on choosing new work differ from that pause, and how `yoyo release` lifts the hold; how naming epics with `yoyo epic` limits the factory to them; which pieces of work join a named epic; and what the harness does with a change request or a comment left on a pull request of an epic's member. It also says how `yoyo landing hold` keeps the harness from landing anything on one branch for a while, and how `yoyo landing release` ends that sooner.

## Pausing everything, and resuming it

`yoyo pause` stops everything the harness would spend on a provider, and
`yoyo resume` starts it again:

```sh
./bin/yoyo pause      # to conserve tokens, or for any other reason of your own
./bin/yoyo resume     # everything parked on it carries on
```

It is one durable switch over the whole machine rather than one item. Every
provider-call boundary reads it before it spends — a developer attempt, each
reissue of one after a refusal, a reviewer invocation, a conversation turn, a
check of a document, the check of a whole epic — and it is read once more as
each call's process is about to start, so no call begins after the pause is on.
A pause whose record cannot be read counts as one that is on, and the call it
stops says so. What it stops has not failed and is made once you resume; for
the document checks, see [below](#document-checks-while-paused).
So a pause placed while a developer is working reaches that run at its next
attempt rather than only reaching the runs that had not started. The flag lives
at the state root rather than under a product, because what makes you pause is
an account or an afternoon rather than any one project — so it stops every
product whose state is kept at that root, which is every product on the machine
unless one of them was [moved](setting-up.md#where-the-state-is-and-moving-it).

A run that meets the pause parks exactly as one waiting out a
[usage limit](waiting-out-a-provider-or-network.md#waiting-out-a-provider-usage-limit) does, on the same machinery
with you as its reset instead of a clock: the park is durable before any waiting
starts, and the item stays claimed with its branch, worktree, and developer
session all preserved. A process already parked acts on `yoyo resume` within
seconds and carries on unaided; one that exited while the pause stood is
continued by `yoyo run <beads-id>`. While the pause stands nothing settles such
a run, however long it stands. Once it is lifted, one that nothing continues
within half an hour is settled by the next
[`yoyo reconcile`](clearing-up-after-interrupted-runs.md) as a run with no process behind
it — its change kept and its stoppage docketed for the development manager —
rather than holding a developer slot until somebody types the command. Nothing is cancelled, so nothing has to be
reconciled afterwards — which is the whole difference between this and killing
processes, where the run lands cancelled and the work has to be developed again
from scratch once
[the claim it left behind](why-work-is-not-starting.md#claims-with-nothing-working-on-them) is given back. A
conversation turn is refused
rather than parked, because there is a person in front of it: saying the same
thing again once the pause is lifted takes the turn that was refused. `yoyo
review` is refused for the same reason, having no run to park.

The honest boundary is that a provider call already in flight is not
interrupted. The flag is read before a call, so a generation that is already
streaming finishes and is charged for, and the pause takes effect at the next
boundary — which for a developer attempt can be minutes away. Stopping a
generation mid-flight would throw away what it had already cost and leave the
run needing the same work again, which is the cost that makes a kill the wrong
verb in the first place.

Time a run spends held is accounted under its own kind, separately from what a
provider's refusals are allowed to spend: a hold never eats a run's
`execution.usage_limit_max_pause` budget, and nothing bounds it, because the
thing that lifts it is you. `yoyo status` — on its "Needs a human" line, and as
a banner over every one of [its live modes](following-a-run.md#following-a-run-a-conversation-or-a-branch-review)
— and the conversation's `/status` all say when the pause was placed, because a
system somebody paused and forgot looks exactly like a system that died.

This pause is this machine's alone. It is never shared with another machine
working the same repository, so one collaborator cannot stop another's machine.
A project that turns [team mode](configuration/publishing.md#working-one-repository-from-more-than-one-machine-team)
on has a shared switch as well, the team pause:

```sh
./bin/yoyo pause --team           # no factory working this repository starts new work
./bin/yoyo pause --team --clear   # every factory starts new work again
```

It is the reference `refs/yoyodyne/pause` on the shared remote, and it is the
shared form of the narrow hold below rather than of this pause: while it is set,
no factory in team mode starts new work the harness chose, runs in progress
finish, and repair rounds and waiting pull requests carry on. An item you name
with `yoyo run` on your own machine is still started. Each factory reads it in
the fetch it makes before claiming an item, so a factory that cannot reach the
remote starts no new work either. `yoyo status` says, above its four lines,
that the team pause is set and who set it, as this machine last read it from the
remote. On a project with team mode off there is no team pause: `yoyo pause
--team` is refused, and a pause reference left on the remote is never read.

This is the broad switch, and there is a narrow one beside it. `yoyo pause` stops
everything including the runs already under way, which park keeping everything
they have; the conversation's [`/hold`](conversation/steering-the-work.md#steering-the-work-from-the-conversation)
stops only the harness choosing new work and lets what is running finish. Reach
for the first when the reason is your account or your afternoon, and the second
when the reason is the queue.

`yoyo release` lifts that narrow hold from a terminal:

```bash
./bin/yoyo release   # the harness may choose work from this backlog again
```

It is the same record `/release` lifts — one file under the product — so it does
not matter which surface placed the hold or which lifts it. It is here because a
hold you did not place is the one you are most likely to meet with no
conversation open: the failure-storm brake holds intake itself when runs keep
blocking, and every report of a held intake at a terminal names this command
beside `/release`. Releasing what is not held is not an error, an item you name
with `yoyo run` was never subject to the hold, and a watching `yoyo work` session
starts choosing again at its next poll. Placing a hold stays in the conversation,
where the reason for it can be recorded with it. Who lifted a hold is recorded
beside the absence — `intake-release.json` under the product, naming the hold it
lifted, when, and by whom: this command, the conversation and its turn, or the
harness and what moved it — because the channel owes you who ended a hold it
announced: [the release is said once, by whom](reporting/slack-messages-that-need-you.md#a-finding-that-needs-your-hand).

### Document checks while paused

While the pause stands, no paid [document check](documents/keeping-documents-true.md),
question about a contradiction, reading of what is built or writing turn starts,
and a pause placed partway through a round or a daily pass stops its next call.

A check the pause stopped is not made and is never recorded as passed. The round
stops there, and its line, which `yoyo status` and `yoyo document due` read, counts
the documents it left for the pause and says why. The first round after you
resume, within about 30 seconds, takes the landings it had not finished with and
every document still behind the code. A question already answered for one of
those landings is not paid for again.

A daily pass stopped partway is still owed that day. It is made again as soon as
the pause lifts, with the checks, writing turns and readings the day had left,
and a restart does not forget it. `yoyo document check` and
`yoyo document update` refuse while the pause stands, and record nothing.

## Working only on the epics you name

Epic mode is for when you want the factory to work on one or more epics and
nothing else, with one exception: the check of a document against the code it
covers, described below. [Working on one epic](epic-mode/working-on-one-epic.md) is the short guide from naming
one to its delivery; this section and the ones after it are the full rules.
Naming an epic is your act alone:

```bash
./bin/yoyo epic start <epic-id> --words "finish this first"      # names it and turns epic mode on
./bin/yoyo epic add <epic-id> <item-id>                          # adds an item to it
./bin/yoyo epic remove <epic-id> <item-id> --words "not needed now"   # takes it out
./bin/yoyo epic budget <epic-id> 40                              # sets or raises its limit, in dollars
./bin/yoyo epic list                                             # shows the record, and where each epic stands as status shows it
./bin/yoyo epic end <epic-id>                                    # ends it; its record is kept
./bin/yoyo epic land design-x                                    # lets one document kept waiting for the epics land now
./bin/yoyo epic keep design-x                                    # keeps it until epic mode ends, and asks nothing more
./bin/yoyo epic send-back <item-id> --reason "she publishes one a pass"   # gives work that moved up back to the role that carried it
./bin/yoyo epic off                                              # back to goal mode
```

`start` is accepted: every way the harness starts work asks whether it may start
under the epics you named. It would be refused, naming each, if one did not. One
command of yours is listed as always starting and does not ask: a review of a
branch that you ask for with `yoyo review`. `make test` reads the whole program
for calls that start a provider's session or take a run's lease, and fails on one
that is on neither the list of ways work starts nor a list of calls that start
none, with why. It also fails on any other code that uses the review behind
`yoyo review`, or that runs that command as a process.

One way of starting work asks and is always answered yes: the check of a document
against the code it covers, made after a landing or on the daily document pass.
So while epic mode is on, checks of documents that belong to no epic still start
and spend on a provider. A check only reads and judges. Writing a revision that a
check calls for is a separate start, and it asks like any other.

`start` refuses an epic whose description is empty, because the check of the whole
epic compares the finished work with what the description asks. It refuses no other
description. An epic still open keeps the description it was named with, so `start`
turning epic mode back on for it is not refused.

`start` records every open item below the epic as its members, and prints that
list. The members are that list and what you add. An item moved below the epic
afterwards, or created directly under it, may not start until you add it, and the
epic itself is not a member. A piece made from a member may start without you once it
has joined, which it does as it is created, on the development manager's one sentence,
`epic_why`, saying why it is inside the epic: see [what joins a named epic](#what-joins-a-named-epic).
A member waits on a prerequisite outside the members, which is not started.
`start` and `add` refuse an item that another open epic has, or that joined one,
and name that epic.

`start` is also refused while open work outside the epic could block a member,
because nothing outside the epics you name starts and the member would wait for
it. From every member and the epic itself, it follows each dependency an item
waits on and each child it holds, at any depth, stopping at closed work and at
work in the epic. The refusal names every open item it reached, its title, the
member it could block and how, and ends with one command that names the epic
with all of them added, such as
`yoyo epic start <epic-id> <item-id> <item-id>`: `start` takes items to add
beside the epic, and so does `add`, as one act. `add` is refused the same way
while the items it adds reach open work outside the epic, and its refusal gives
the one `add` that brings them all in. Both read the links from the tracker each
time, and are refused where it cannot be read.

While epic mode is on, a role is refused a link that would make a member, a piece
that joined, or the epic itself wait on open work outside its epic, or hold such
work as a child: adding the dependency, moving the work under it, creating an
item under it, or proposing new work under it. A proposal is checked when it is
made, so it is neither admitted nor put to you, and again when it is carried out,
whoever decided it, you included: one refused then creates nothing, is no longer
waiting on anybody, and its refusal is recorded on it. The refusal goes to the role, names the member, the item and the
`yoyo epic add` that would bring it in, and nothing is changed. The one creation
allowed is the development manager's split of a member or a correction the epic
owes: it joins as it is created, on the sentence she gives in `epic_why`, and is refused,
with nothing created, where she gives none. A developer's landing that names
such work as what its item waits on is held to the same rule: the item is parked
instead, and the parking reason names the epic and the add. Your own commands, and
changes a person makes to the tracker directly, are never refused, and no link is
ever removed.

Such work can still come to block a member: a link made before this rule, one a
person wrote to the tracker directly, or closed work opened again. On each
scheduler pass while epic mode is on, the harness follows the same links from
every open epic, and for each open item outside it finds, it files one question
to the Lead Product Manager, naming the epic, the member, the item, the link and
the `yoyo epic add` that would add it. Its identifier is written into the epic's
progress first, in `epic-progress.json`, so one item is asked about once for one
naming, a restart files nothing twice, and a pass that cannot read the tracker
files nothing and tries again on the next. `yoyo status` names it as the Lead
Product Manager's step while the item is open and outside, and Slack sends it to
you directly once, for your information. The item never joins on its own and
starts nothing; her answer is to have the work rewritten so the member no longer
needs it, or to ask you whether to add it. A build older than this one refuses a
progress file holding such a question, and so starts nothing.

`remove` takes one item out of an open epic, a member or a piece that joined it.
It is also your answer no to a question the harness put to you about whether an item
that never joined belongs in the epic, a finding or a piece: it keeps that item out,
the record marks it as kept out rather than taken out, and the question leaves
`yoyo status`, the dashboard and the Blocked list. Your words are required and kept,
with when it was taken out and, for a member, when and how it had been put in. The item no longer starts, a run under way for it
waits with its work kept, and another epic may have it. A piece that joined and was
taken out cannot join again. `add` puts an item back, and the record keeps the
removal. `remove` prints each piece that came from the item, which stays, with the
command that takes it out. It refuses an epic that was never named or has ended, and
an item that is not in it and that you were not asked about, or that is already out;
where the epic's progress cannot be read it takes out only an item in its recorded list.
Keeping out an item that never joined leaves an earlier check of the whole epic standing,
because that check never read the item. A build older than `remove` refuses a record that has a
removal, and so starts nothing; likewise a build older than keeping an item out refuses a
record holding one kept out, until it is moved onto the newer build.

`budget` sets the limit on what an open epic may spend, in the cost the provider
reports, in US dollars. There is none unless you set one, and running it again
replaces it, to raise or to lower it. It is kept in the record of named epics with
when you set it, and `list` shows it. Once what the epic has spent reaches the limit,
nothing new starts in it: the scheduler does not pull its members, and neither a run
you name nor a fresh run the development manager decides after a stop begins. Work
already started finishes its repairs, its review and its landing, so the epic may end
above its limit, and `yoyo status` says by how much. A build older than `budget`
refuses a record that has one, and so starts nothing.

What an epic has spent is the provider reported cost of every run whose start was
written down for that naming of it, each run's developer, reviewer and repairs
included. A run written down for two epics, such as a document answering both, is
shared equally between them, so nothing is counted twice, and what an item cost
before you took it out stays counted. Each judgment of what joins the epic, of a
piece that may join or of a review comment, and each check of the whole epic is added
at the provider reported cost recorded under its own identifier, and so is each role
pass an event of the epic woke. A run that cannot be priced from all of its record,
and a judgment, check or pass whose cost is not all recorded, is counted beside the
figure as unknown, never as costing nothing, and is never counted toward the limit.
Each time the project's checks, or an environment's test, were run for the check of
the whole epic is counted too; those runs call no provider.
`yoyo status` shows the figure for each epic that has spent anything or has a limit,
with how many runs, judgments of what joins it, other paid calls and role passes it
is over, says when it reaches four fifths of the limit, and gives the command that
changes it.

`end` leaves epic mode on, the last epic included, and `off` ends no epic. While
epic mode is off you can still add to an epic or end it. `start` on an epic you
ended names it again, with the items below it now. `start` on an epic still open
while epic mode is off turns epic mode back on and changes no members; it prints
each open item below the epic that is not a member, with the command that adds
it. Whenever `start` turns epic mode on, it prints every other open epic that is
worked on again, with the command that ends each.

The record is `epic-scope.json` in the product's state directory. All but `list`
are [refused from a process the harness launched](steps-only-you-can-take.md#where-a-finding-that-needs-your-hand-goes),
for a role or on its own schedule.

The harness keeps what it remembers about each epic in `epic-progress.json` beside
that record, which your commands never write: the pieces that joined it, review
comments acted on, checks of the whole epic, its delivery, and each start and paid
call, written down before it is made. For now the starts of runs are written there,
each pointing to the run's own record, and [the pieces that may join](#what-joins-a-named-epic)
with each role's decision and each judgment about them. There is one entry for each time you
named an epic, so an epic you ended and named again starts with an empty one and
the old entry is kept. Beside the entries, not in any one of them, it keeps each
member tied to the other item whose landed change delivered it, written when the Lead
Product Manager closes the member with `delivered_by`, so naming an epic again keeps
those ties; a later tie for the same member replaces the earlier one, which is kept
as history. It keeps there too each member she closed with `changes_no_file`, because
a role did its whole work in conversation and no file changes ([which epics the factory works on](epic-mode/which-epics-the-factory-works-on.md)
says how status counts one). A build older than ties refuses a progress file holding
one, and so starts nothing while epic mode is on. `epic-progress-begun.json` lists the namings whose entry was
begun, which shows that an entry once existed. Neither file is made until the first
run starts in an epic you named, the first piece joins or is put to be judged, or the first tie is written, and neither is read to decide a start while epic
mode is off. While it is on:

- Either file being there and not readable whole refuses every start that asks
  about the epics, as a record of the named epics that cannot be read does. Your
  own conversation goes on. `start` of a new naming and `add` are refused too.
- An epic listed as begun with no entry, or with an entry that is not empty and is
  not listed, starts nothing. Other open epics carry on. `yoyo epic end` and then
  `yoyo epic start` begins it again.
- Both files missing reads as nothing kept yet, and what they held is lost.
  `yoyo status` says so where a run of the epic is older than anything kept of it.
- An item found in two open epics, which only a file changed by hand can cause,
  starts in neither until you end one of them, or take the item out of one.

Both files are shared by every build of the harness that is running, which for a
while after a new build lands can be two. From this build on, a field in either
file that a newer build added is no reason to refuse it: deciding whether
something may start steps over it, says once in that process's error output
which fields it stepped over, and writes nothing. When the harness writes the
file, it writes such a field back where it was, and where it cannot tell where
that is, it refuses the write, naming the field and the file, rather than lose
it. A file whose `record_version` is higher than this build knows is still
refused, naming the version, the file and the build that wrote it, until the
process is moved onto that build. A file with no `record_version` is version 1.
The earlier builds named in this guide as refusing a file that holds something
they predate still do, until they are moved onto a newer build.

A run of a member is written down before it is reserved. One that is then refused
is taken back out, and one that cannot be written down is not started.

### What joins a named epic

Five acts make a piece that may join the epic without you: the development manager
splitting a member or replacing it, her correction for a check of the whole epic, her
correction for a review comment, and the Lead Product Manager admitting a finding or a
build piece, both described below. The role that makes the piece says in `epic_why`, in
one sentence, why it is inside the epic, and it joins in that act with no reviewer
session asked. `yoyo status` shows the role, the conversation and turn, and the sentence.
Without the sentence nothing is created, and the refusal shows an example of it.

The harness makes its own checks first: the epic is open, the piece was made by one of
the five acts, what it was made from is in the epic, you did not take it out, no open work
outside the epic could block it, and there is room. Where one of them stops it, the item is
created and does not join, and the reply says which. The role can let it in later with
`epic-piece`, described below. Each piece the development manager lets in is listed once
at the start of the Lead Product Manager's next turn, with what it was made from and the
sentence. The list asks nothing and starts no pass.

A piece that one of the five acts made and no role decided, such as one a check stopped,
is still judged two minutes or more after it is made. A session in the reviewer's role that
wrote nothing it judges is given the epic's description as it read when you named it, the items you took
out with your words, the text of what the piece came from, and the piece's title,
description, design guidance and acceptance criteria. The design guidance is shown to be read, but it is not part of the piece's text for judging: that is its title, description and acceptance criteria only, so a change to the design guidance alone holds nothing. What it came from is the member's title,
description and acceptance criteria as they read when you put it in: `yoyo epic start`
and `yoyo epic add` copy them beside each member, so a later edit of the member does not
widen what its pieces may ask. A member you put in before this copy was kept is copied
the first time a piece of it is judged, marked as copied late, and that copy is used
from then on. For a piece split from a piece that joined, it is that piece's text where
it reads as it was let in or judged inside; for a correction, what the check of the whole epic
found missing. A member you took out gives nothing, and a piece of it does not join.

Where it answers that the piece asks only for what the description or what it came from
already asks, the piece joins and may start, so a piece that carries out part of a member
you added joins, whatever the description says. Where it answers that the piece asks for
more than both, or cannot tell, the piece does not join and starts nothing, and it is a
question about scope for the Lead Product Manager, which `yoyo status` names. Who may
decide such a piece without a judgment is said below.

A piece judged outside, or cannot tell, before the text of what it came from was given,
whose question has no handling yet, is judged once more with that text. Judged inside,
it joins where there is room, and its progress entry records that the judgment
answered its question. The report stays in front of the Lead Product Manager, marked
beside it as already answered, with the piece that joined, so she records that nothing
more is needed rather than asking you to add what you already put in. Judged outside again, the same question stands and
no second one is filed.

A question about scope is a report the harness files to the Lead Product Manager,
naming the epic, the piece and the text judged. Her handling of that report is her
answer, and nothing else counts: not a note, and not what the item says. Until her
handling is recorded, an edit to the piece is judged by nobody; after it, the first edit
seen is judged again. Where the epic cannot be delivered without the piece, or a person
asked for it in review, she handles the report as needing you, for the reason of lifting
a hold you placed. Her handling decides only that you are asked: the harness then writes
you one question for that piece, sent to you directly once, with the commands built from
the epic and the piece and her words beside them as her reason. Every such question offers
two answers. A piece that never joined is offered `yoyo epic add <epic> <piece>`, which
puts it in, or `yoyo epic remove <epic> <piece> --words "<why>"`, which keeps it out with
your words. A piece that joined and whose edited text an earlier build judged outside is offered
`yoyo epic add <epic> <piece>`, which keeps it as it now reads, because an item you added
is never compared again, or `yoyo epic remove <epic> <piece> --words "<why>"`, which lets
the epic be delivered without it. Until you answer, the piece starts nothing, nothing more is judged, `yoyo status`
shows the step as yours with the same commands, and the other members carry on. While a
piece waits on its text it does not count as work ready to start.

A piece that joined starts a developer only on a title, description and acceptance
criteria that a role decided, or a judgment found, to be inside the epic. A change to its notes, priority, labels or design guidance
changes nothing. When that text changes, no developer session starts on it, and a
run already under way waits before its next one with its work kept. Where the Lead Product
Manager or the development manager makes the change, whichever of them let the piece in,
the edit says in `epic_why` why the piece is still inside the epic and the piece goes on
at once; without that sentence the edit is refused and nothing is changed. A change made
any other way, by another role or in the tracker by hand, leaves the piece waiting as a
step the Lead Product Manager owes: she decides the new text in or out with `epic-piece`,
and no reviewer session judges it. A piece put back to a text that was inside goes on at
once. An item you named or added is never compared.

A role may also decide a piece that exists, in or out, with the `epic-piece` action in
its conversation and a reason. The Lead Product Manager may decide any piece made by a
split, a correction, a finding or a build piece. The development manager may decide only
the ones that are hers: a piece she split from a member or wrote in its place, and a
correction. A role's decision about a text stands over any judgment of it, so a piece
decided in joins and may start with no judgment made, a question about scope filed
about it is marked as answered.
A piece decided out is judged no more, whatever its text becomes, and you are asked
nothing about it. The development manager cannot let in a piece the Lead Product Manager
decided is out, and no role can let in a piece you took out.

Deciding out a piece that had joined stops it. It starts no further session, a run under
way waits before its next one with its work kept, and the epic can be delivered without
it. It still counts toward the most that may join. Stopping is refused once the piece's
change has landed, is being landed, is in the merge queue, or is on a pull request GitHub
still has to merge. A change the merge queue handed back, a pull request handed back for a
fresh run, and one whose merge GitHub dropped have landed nothing, so a piece can be
stopped while its change is worked on again. The Lead Product Manager may let it back in
later, and its run then goes on; the check of the whole epic is owed again. A piece is let in only
while its epic is open, what it was made from is still in the epic, no open work outside
the epic could block it, and there is room. A refusal says which of these stopped it, and
deciding again what is already recorded changes nothing. You can still take a stopped
piece out with `yoyo epic remove`, or put one in with `yoyo epic add`, and then no role
decides it.

The most pieces that may join one naming of an epic, by any of these acts together, is
twelve, or twice the number of members you have put in, whichever is larger: twelve for
an epic of two members, forty for one of twenty. It is worked out from your record of the
epic each time, so only your own `yoyo epic start`, `add` and `remove` change it; a piece
that joins does not raise it, and no setting does. A piece you took out still counts and
cannot join again; an item you add yourself is not counted. Where you take members out
and the limit falls below what has joined, those pieces stay and no more join until there
is room.

A piece turned away only because the limit was reached is judged once there is room,
such as after you add a member, the piece that has waited longest first. Judged inside, it
joins, and a question already filed about it is marked as answered. Judged otherwise, that
question stands with the new reason, or one is filed where there was none still open. One
you kept out, or whose member you took out, is not judged again.

No other item joins: not one created under the epic itself,
moved below it, made a prerequisite of a member, or created by another role, apart from
the finding and the build piece below.

While epic mode is on, the Lead Product Manager may admit work from a report and name,
with `epic_finding` on the creation, the one open epic the finding may belong to. The
item is not put under the epic, and it joins on its `epic_why` as any piece does. Where a
check stopped that and she has not decided it, a reviewer session that neither found it nor wrote it is
given the epic's description as you named it, each member's text as copied, the items you
took out with your words, the finding's text and the report it came from. Judged inside,
and while there is room, it joins and may start. Judged outside, or cannot
tell, or with as many joined as may, or where it waits on open work outside the epic, it
does not join and starts nothing; the harness asks you once, shown under "Needs your
decision". The question is said in the finding's own Slack thread and is never sent to
you directly, because nothing waits on your answer. It names the finding, the report and
why it did not join, with both answers built from the identifiers: `yoyo epic add <epic> <finding>`,
listing any open work it waits on, puts it in, and
`yoyo epic remove <epic> <finding> --words "<why>"` keeps it out, records your words, and
takes the question off `yoyo status`, the dashboard and the Blocked list. Nothing waits on
your answer and the epic carries on, and the finding
is never judged again, unless it was turned away for the limit alone and there is room
again. The Lead Product Manager can still decide it in or out. Where the limit is why, the question says how many pieces have joined and how many
may. An item that already existed never joins this way, and the field
is refused while epic mode is off or where the epic it names is not open. A finding that
joined is like any other piece that joined.

While epic mode is on, the Lead Product Manager may also admit an item that carries out
one build piece a member's landed design or ruling names, with `epic_build_piece` on the
creation naming four things: the open epic, the member, the document by its identifier,
and the build piece by its name as the document writes it. The item is not put under the
epic. The harness refuses it while epic mode is off, where the epic is not open, where the
member is not in the epic or you took it out, where the document is not on the target
branch or does not write that build piece, beside `epic_finding`, `epic_check` or
`epic_comment`, and where an item was already admitted for the same build piece of the
same document. It records the commit of the target branch the document was read at. The
item joins on its `epic_why`. Where a check stopped that and she has not decided it, a
reviewer session that wrote neither the item nor the document is given what a finding's
is, with the document as that commit holds it in place of a report. It answers inside
only where the item asks for what the build piece asks and no more, and that is already
asked by the epic's description or a member's text: a role writes the design, so the
design never widens what you named. Judged inside, and while there is room, it
joins and may start, and counts toward the limit. Otherwise it starts nothing,
and you are asked once, exactly as for a finding, naming the member, the document and the
build piece. It may wait on another build piece of the same design that joined first; one
waiting on a piece that did not join waits on open work outside the epic, and does not
join.

`yoyo status` shows under each open epic every item that joined without you, by which
act and from what, with the reviewer's reason or, where a role decided it, the role, the
conversation and turn, when and why; each piece a role stopped or left out, the same way;
how many have joined and how many may, and each finding or build piece it asked you about.

A watching scheduler makes the judgments beside its other work. The pause is read
before each, so none is sent while `yoyo pause` stands. Each is written down before it is sent. After a restart its record
is looked up first: one that was never sent is sent, one that answered is used, and one
whose result nothing shows is not sent again, and the development manager decides. One
the provider refused, or whose session failed, stalled or ran out of time, is tried
again after half an hour; after six sessions that ended without an answer the
development manager decides. Its cost is in the cost log
under its own `review-` identifier. Once a piece is recorded, a build older than this
refuses the file and starts nothing while epic mode is on.

### A change request on a member's pull request

Where a member's change waits on a pull request for a person to merge, a review that
requests changes, or a comment on a line of the change, is judged against the epic
before any repair answers it. The harness first writes the comment's forge identifier
into the epic's entry in `epic-progress.json`, and then reserves the judgment. A session
in the reviewer's role that wrote neither the change nor the comment is given the
epic's description as it read when you named it, the items you took out with your
words, the member, and the comment. Where it answers that the comment asks only for
what the description already asks, the existing repair answers it on the same pull
request, once. Where it answers that the comment asks for more, or cannot tell, no
repair starts, and it is one question about scope for the Lead Product Manager, a
report naming the comment, the member and the judgment. Its identifier is written into
the comment's entry before the report is filed. Because a person asked for it in
review, she may ask you whether to add it as a new item, with `yoyo epic add`.

The same comment read twice, or read again after a restart, is judged once: the
judgment written down with it is looked up rather than sent again, and one whose result
nothing shows is not sent again, and status names it as the development manager's to
decide. A judgment that cannot be made now, because the pause stands or the naming has
ended, leaves everything that was said on the pull request for the next check. An
ordinary comment still goes on the development manager's list unjudged, and a pull
request the harness merges itself, such as a merge queue candidate's, is not read for
feedback at all, as without epic mode.

This holds while the epic shows Delivered, handed over, too. While the repair runs the
epic is Working, and status names the repair. Once the repaired change is approved, the
check of the whole epic is made again on the new approved heads before the epic is
shown as delivered again, and that check is not a round of correction.

### A comment on a member's merged pull request

Every other reader of pull request feedback stops once a pull request is no longer
open. While you have an epic named and not ended, the forge check also reads each
member's merged pull request: the one whose merge, with its merge commit, the harness
recorded for that member. It reads them on the same schedule as the pull requests
waiting for a person's merge, with the same rule for whose words count, so the
factory's own comments are left out, and approvals are not feedback. Only what was
said after the merge is read, by the merge time the forge reports on the pull request
itself, so a comment made after the forge merged it and before the harness recorded
the merge is read too. A pull request closed unmerged is not read,
because the item already went back to the Lead Product Manager, and a member done with
no pull request has nothing to read. With no epic named, or once you end the naming, no
merged pull request is read.

While the epic is not delivered, each such comment is written into the epic's entry in
`epic-progress.json` by its forge identifier, together with the one correcting piece it
owes, in the same write and before anything else is done with it. The same comment
read twice, or again after a restart, owes that one piece. Status names it as the
development manager's step: she writes the piece with a `create` whose `parent` is the
epic, whose `epic_comment` names the comment as status shows it, and whose `epic_why`
says in one sentence why the piece is inside the epic. The harness refuses
that creation, saying why and creating nothing, where that sentence is missing, no
correction is owed for the comment, or a piece was already written for it. It writes the piece's identifier into the comment's entry
first and then a note of fixed form on the piece, and the piece joins the epic in that
same act, on the sentence, with no reviewer session asked. Where one of the harness's own
checks keeps it out, such as there being no room, the reply says which, and either role can
let it in later with `epic-piece`. A reviewer session that did not write it, given the
epic's description, the member and the comment, judges it only where no role has decided
it. Judged outside, or where the session cannot tell, it
is a question about scope for the Lead Product Manager. Once that piece is closed, is
no longer in the tracker, or is decided out by either role, before it joined, it asks her nothing more: status names
a piece in its place as the development manager's step, and the harness lets her
write one, keeping the earlier piece's identifier in the comment's entry.

A comment read once the epic is delivered, integrated or handed over, becomes one
parked work item that starts nothing, for the Lead Product Manager. The comment is
written into the epic's entry first, and the item's identifier after the harness files
it; the item's notes carry a line naming the epic and the comment, by which the harness
finds it again if it stopped in between. So the same comment read twice, or again after
a restart, makes one item. Status shows it beside the epic, with the command that adds
it, and every turn of the Lead Product Manager's conversation, including one your own
message starts, opens with it, until it is added or closed. Filing it starts no role's
pass. She decides what it needs: where it should be done she asks you whether to add it,
and `yoyo epic add <epic> <item>` puts it in and opens the epic again, after which she
unparks it; where it needs nothing she closes it.

An epic whose standing status cannot work out is skipped for that reading: what was said
on its members' merged pull requests is neither acted on nor recorded, and is read again
by the next check.

## Holding landing on one branch

Your own script may need the harness to land nothing on a branch for a while: a
release being cut from it, or a migration that must not see new commits.
`yoyo landing hold` says so for one target branch:

```bash
./bin/yoyo landing hold staging --for 2h --reason "cutting release 1.2"
./bin/yoyo landing release staging   # ends it sooner
```

`--for` and `--reason` are both required, and the duration may not be more than
four hours. The hold ends on its own at the time it names, so a script that
stops before it releases cannot leave landing stopped for good. While it stands,
checks and reviews carry on, and a change that is ready to land on that branch
waits with its evidence kept, then lands once the hold ends. Releasing a branch
that is not held is not an error.

`yoyo status` names each hold under its four lines: the branch, the reason, when
it was set, and when it ends. This is not [`yoyo pause`](#pausing-everything-and-resuming-it),
which stops everything the harness spends on a provider, and it is not the
intake hold, which stops the harness choosing new work. It holds landing on one
branch, and only on the machine it was placed on. Like `yoyo pause`, it is
refused from a process the harness launched for a role.
