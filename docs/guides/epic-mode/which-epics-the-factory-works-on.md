---
id: which-epics-the-factory-works-on
kind: guide
title: Which epics the factory works on, and where a named epic stands
covers:
    - internal/maystart
    - internal/epicscope
    - internal/epicprogress
    - internal/epicwake
    - internal/epiccost
    - internal/cli/epic.go
    - internal/cli/epicdocuments.go
    - internal/readmodel/epics.go
    - internal/readmodel/epicstate.go
    - internal/readmodel/epicsteps.go
    - internal/readmodel/epicdocuments.go
checked_at: af58cd1b07f6025780ff4c335ab6882e71ec6d91
built: built
parent: epic-mode
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-12T08:00:00Z
    reason: moved out of docs/operations.md into the epic-mode guides folder, a piece of splitting the operations guide by reader (yoyodyne-9f8d.42); the sections 'Which epics the factory works on' and 'Where a named epic stands' are moved as they were, with only their relative links fixed for the new folder and this opening paragraph added
---
# Which epics the factory works on, and where a named epic stands

Part of: overview > epic-mode

This guide is for an operator who has named epics and wants to know what the factory does while epic mode is on, and how to read where each named epic stands. It answers which ways of starting work ask about the named epics and what happens to a start that is refused; how the roles are woken by an epic's events rather than by the clock; what becomes of a document written while epic mode is on; and what `yoyo status` and `yoyo epic list` say about each epic. [Working on one epic](working-on-one-epic.md) is the short guide from naming an epic to its delivery, and [choosing what the factory works on](../choosing-what-the-factory-works-on.md#working-only-on-the-epics-you-name) has the commands that name and change them.

## Which epics the factory works on

The operator can name epics, and the factory then works only on the items
recorded for each and the pieces that [joined it](../choosing-what-the-factory-works-on.md#what-joins-a-named-epic): that is
epic mode. A product that has never named an epic is
shown nothing about them.

While epic mode is on, these starts ask about the named epics, beside every
other check, and are refused for an item outside them: the scheduler's pull, the
test run that checks whether a hold on new work can lift, a fresh run or a
repair the development manager decided, a repair from feedback on a pull
request, a run you name, the run that resolves a conflict in the team's branch
(asked about the item the development manager named), the run that brings in
a pinned outside file (asked about the item its record is for), the attempt to
repair a change the merge queue handed back because its target moved, the three
ways an ended run is put back to work, below, finishing an interrupted merge,
continuing a silent run or one whose checks ran out of time, and a new run that
publishes a document. A run already begun is asked too, below. A refused item is
free to start, subject to every other check, once it is added to
an open epic, [joins one](../choosing-what-the-factory-works-on.md#what-joins-a-named-epic), or epic mode is turned off.

An item the scheduler passed over for being outside the named epics keeps that
reason on the item, which `yoyo status` and the dashboard show. Once the item is
added to an epic, joins one, or epic mode is turned off, the reason no longer
holds and the watch session takes it off. Each item is a read and a write of
the tracker, so when hundreds lapse at once the session fills its free developer
slots first and clears only a few at each look for work, carrying on at the
next. Meanwhile status says the session is clearing old reasons and how many
items still carry one, rather than calling the line stalled.

A refusal of one of the three ways an ended run is put back to work, or a
decision that could not be made, leaves everything as it stands, and the next
check asks again:

- **Bringing a change queued to merge on GitHub up to date.** The merge is not
  withdrawn, nothing is written on the item, and the run's record gains only the
  reading of GitHub's checks every check makes. It is not handed to the
  development manager as a stopped run, however long the merge has waited. A
  merge still queued lands by itself if its checks come to pass. A change whose
  merge GitHub dropped, or whose wait on its target's red check has ended, waits
  the same way. `yoyo reconcile` says which and why.
- **Bringing a change that waits for a person's merge up to date.** The run goes
  on waiting, nothing is withdrawn and nothing is noted on the item. A merge or a
  closing by the person is still settled.
- **Taking up the checks of a run that stopped because GitHub refused the
  harness's login.** The run stays stopped with its branch and checkout, its
  entry on the development manager's list stays open, the item is neither noted
  nor claimed, and no attempt is spent. The next stopped run is still looked at.

While an update of either of the first two is due and the named epics refuse
it, the list of unpublished pull requests the development manager is shown leaves
that change out, however old it is, and one listed earlier drops off; `yoyo status`
still shows the refused start. A merge GitHub dropped whose head is behind its
target is left out the same way. What shows the update is due is the refused start
itself: the check that was refused records it naming the run, and the list leaves
a change out only where that record can be read, names this run under the update
that fits the change, was refused within the last hour, and the named epics still
refuse the update. A later check that finds no update due takes the record away —
a head level with its target, checks passing, still running, run again or failing
on the change itself, a wait on the target's red check, a merge in progress on
GitHub, a pull request no longer open, or a run that cannot be brought up to date
— and so does one that cannot tell, because GitHub's checks, or how far behind the
head is, could not be read. Such a change is stuck for another reason and is
listed as usual. A check that hosts no runs still records a refused update of a
queued merge, and takes a record away where it finds no update due; one of a
person's merge stops there before it asks and leaves the record as it is. The hour
bounds how long a record a check could not take away hides a change, so after the
harness has been stopped for longer than that a change may be listed until its
next check.

A change is also listed as usual where the record of the named epics could not be
read, its pull request is closed, its merge failed for another cause, or the
harness could not bring it up to date whatever the epics named. So is one
returned to her because a decision of hers could not be carried out. Once its
item is added or joins, or epic mode is turned off, a change still unpublished
past `triage.stuck_merge_age` is listed again.

A document may be published where the work items it answers include a member of
an open epic, or the open epic itself. It answers each item its owner listed,
the one its latest revision names, and the one the approval it recorded names by
its reason's first word. A revision that only adds links its owner was asked for,
from a document down to its children, may be published too
([writing a document](../documents/writing-a-document.md)). A refused document stays confirmed and waiting
with nothing counted against it, and the harness starts it once it is allowed; a
document run already recorded carries on to its end.

A fresh run or repair the development manager decided for an item outside them
is written onto the item's triage record as waiting, with the command that adds
the item, rather than as refused or as a decision nothing attempted. It is not
critical on her list, is not counted under "decisions not carried out", and is
said on the not-startable line as waiting on the epics you named. Nothing is
spent and nobody decides it again: the first pass after the item is added or joins, or
after epic mode is turned off, carries it out. A decision that waits because the
record of the named epics could not be read is recorded the same way, saying so.

Bringing the target branch up to date with the team's branch
(`execution.upstream_branch`) asks at the forge check that finds an update due,
before anything is set aside, recorded, built, checked or reviewed. With epic mode
on it starts while any epic you named is open, and is refused when none is, or when
the record of them could not be read. A refusal leaves the update due, and a merge
or a waiting conflict run an earlier check left as they were; it records no attempt
and tells nobody. Each later check works out from the branches whether an update is
due and asks again. Following a pull request already opened, landing a merge already
checked and approved whose commit is still kept, and saying why a conflict or a
refused merge waits go on without asking. A review a restart ended asks before it
begins again, and so do the checks of a merge a conflict run made and the rebuilding
of an approved merge whose commit is gone.

The [judgment of whether a piece joins](../choosing-what-the-factory-works-on.md#what-joins-a-named-epic) asks before it is
sent, and starts only for a naming of an epic that has not ended and whose progress
can be read. Nothing is kept of a refusal, because the piece itself is listed as not
judged. The [judgment of a change request](../choosing-what-the-factory-works-on.md#a-change-request-on-a-members-pull-request)
asks the same way, and a refusal of it keeps nothing either: the change request starts
no repair, and is read again by the next check of its pull request.

A review you ask for with `yoyo review` is your own command. It always starts,
does not ask, and nothing is kept as refused for it.

A role's pass asks too, when it has come due and before anything is claimed for
it: its recurring pass, and one started by an event, a label, a request, a
critical report, an automatic hold or a refused tracker block. With epic mode on,
no pass starts by the clock and no program manager's pass starts at all. A pass of
the Lead Product Manager, the development manager or the architect starts only
while a named epic is open, and then only because something waits on that role:
a step `yoyo status` names as owed by it in an open epic, a report waiting on it
that names an item of an open epic (one waiting on a program manager that does
goes to the Lead Product Manager), a critical report waiting on it, a question about an intake message
waiting on the Lead Product Manager, for her, an
architect's design or ruling that landed naming build pieces, for the Lead Product
Manager, a link to a child document missing for a day, for the role that owns the
parent document, feedback left after an epic was delivered, for the Lead Product
Manager, while another epic is still being worked, an item of an open epic the
Lead Product Manager named first for the development manager's or the architect's
next pass, for that role, or a document revision held for the development
manager's decision that answers, covers or names an item of an open epic, for
her. Nothing else has to happen in any epic for those last two to start the
pass, and the hold on new developer runs does not stop it. A member a held
revision answers waits on her, whichever role's conversation carries it: status
names her step as her list of held revisions words it, and her pass is given
that list. What waits on you or on something outside starts nobody,
so a day in which every epic waits on you costs no pass. Such things are gathered
for ten minutes, so several at once cost one pass, and the pass is told what they
are. One that a pass leaves as it was comes back an hour later; after two such
passes it goes to the Lead Product Manager, and after two of hers it is shown on
`yoyo status` as a problem and nothing more starts for it. A revision held for
the development manager goes the same way. An item named first is the exception:
the Lead Product Manager put it to that role herself, so it never goes to her;
after two passes of that role leave it, it is shown on `yoyo status` as a
problem naming that role and what it has to do, and nothing more starts for it
until the item is named first again. A pass woken for an item named first that
took it ends the request, as any pass of that role does. A pass that published
or recorded at least one document moved its work forward instead, whether it used
all its turns or finished with some left: the next pass for that work starts
about ten minutes after it ends, and it is not one of the two, so work done a
document at a time, such as a header on every design or a part description each
pass, keeps going until it is finished. A role's next pass starts sooner than any
of this, within a minute, where two or more such things wait on it, or where one
does and its last pass ended with more to do and did not fail; it is told of everything waiting on
it, and the pass counts toward the two like any other. That happens at most three
times in a row, and not again after such a pass that carried nothing out, until a
pass has started in the usual way. Work that moved up can
be sent back to the role it moved up from: by the Lead Product Manager from her
pass, with the `send-back` action naming the item, or by you with
`yoyo epic send-back <item> --reason <why>`, which status names beside each such
problem. The role is woken for it about ten minutes after the harness next looks
at the epics, is told who sent it back and why, and its count of passes starts
again, so it moves up only after two more passes of its own leave it as it was.
Sending back is refused, with nothing changed, where the work never moved up,
where nothing of an open epic about the item waits on anyone, or where no enabled
recurring task wakes that role, because work sent there would wait on nobody.
Parking or releasing the item changes none of this: the count is kept on the
epic's work in `epic-wakes.json`, not on the item. Where the open epics' work is
held only by parked items and developer slots have had nothing to start for
`execution.goal_review_idle_after`, the factory has stalled on them, and that
stall wakes the Lead Product Manager as an event of its own, once for each
stretch of idleness and set of parked items, naming each item with its parking
reason and when it was parked ([reading where things stand](../reading-where-things-stand.md)). Some of the steps
status names come from records of their own rather than from the members' runs:
a member with neither a description nor acceptance criteria wakes the Lead
Product Manager; a follow-up about a member that has fallen due wakes the role
that owns it; an undecided change proposed to a document of the architect's that
a member needs, because it is labelled needs-design or names the document's file,
and a document the architect wrote answering a member that a run handed back,
wake the architect. A member whose change was too large to review is a stopped
member, decided as any other. The architect's pass over the items labelled
needs-design, the one a new label starts and the daily one, does not start while
epic mode is on: a member of an open epic held for design wakes her as a step of
that epic, and the label on an item outside every epic waits until epic mode is
turned off. A member whose design or ruling she has already written, where that
document waits only on you — for your approval, or for you to put it in a
repository the harness cannot reach — wakes nobody: status names it as waiting
on you, with the document, and the epic reads **Waiting on the operator** where
nothing else is left. A paid call made for an epic whose result cannot be
known is reported to the development manager; once she handles the report the
harness makes the call once more, and if that result cannot be known either it is
reported to the Lead Product Manager and nothing more is sent until she handles
it. A pass started this way runs in a provider session of its own, as every
recurring pass does, and is given less than one: the role's instructions and
memory, the account of its previous pass, the product intent whole, and a
message naming the events, the description of each epic they are for as it was
copied when you named it, the members they concern, and the reports that are the
events in full. The message also puts to it the oldest undecided changes
proposed to the role's own documents, and the approved ones it has not yet
written, read and bounded exactly as its recurring pass is put them, so a
proposal is not left undecided while epic mode keeps the clock from starting
that pass; where none waits, the message says so in one line. It is not given
the rest of the queue, the triage docket, the list of shipped documentation, the
pile of reports or its recurring task's own instructions; it reads any of them
by name when it needs one. No turn is sent only to keep the provider's cache. What each such
pass cost is part of the cost of the epics it was for, shared equally where it
was for more than one, and the record of those passes (`epic-wakes.json` in the
product's state directory) keeps for each the events it was sent, how many turns
it took and how large what its sessions started from was, so the saving can be
measured. Turning epic mode off brings the passes by the clock and the
architect's needs-design passes back. A pass
already begun takes all its turns. The review of unmet goals does not start at all.
Each query in the intake section of your configuration is still read on its own
schedule, whether or not an epic is open, because you wrote it there; the intake
hold, the intake brake and the daily limits apply as always, and a record of the
named epics that cannot be read stops the reading, saying why. An item a message
admits is in no epic, so it starts nothing until you add it with `yoyo epic add`
or turn epic mode off, and it is listed with the other work outside the open
epics. What the reading costs is intake's own and is charged to no epic. The quick check of the documents a landing
touched, and the scheduled document pass's checking, run for every document,
inside the open epics or outside them, as they do with epic mode off
([the quick check after each landing](../documents/keeping-documents-true.md#the-quick-check-after-each-landing)).
The scheduled pass starts a writing turn only for a document inside an open
epic, one that answers an open epic or a member of one or covers code such a
member touches; a document outside that a check finds untrue stays at needs
update until epic mode ends, an epic covering its code is named or extended,
or you run `yoyo document update` for it.
`yoyo document check` is your own command and always runs. A refused pass changes nothing else: its schedule,
events, requests, labels and reports wait as they were, it is not recorded as
missed, and the pass after it in the order starts. An automatic hold is placed
whatever the answer; the development manager's refused pass over it is tried again
at each poll while the hold stands, and is lost if the session restarts first. Your
own conversation with a role always starts.

Putting a stopped run to the development manager is a pass of hers started by an
event, and asks before anything is claimed or sent. While it may not start, the
run, its attempts and its kept change stay as they are, and nothing is recorded as
failed. `yoyo work` says the delivery is still due and why. Each stopped run is
counted once, after a restart too, and the delivery is made at the first pull that
may make it. A change in the merge queue and everything else that needs no
judgment of hers goes on meanwhile. A turn already started finishes and its reply
is recorded; one a restart ended asks again first.

A run already begun when epic mode is turned on finishes the step it is in. If its
item is outside every open epic, it then waits before its next call to a provider,
and its record says it waits for its epic. It gives back its developer slot and
keeps its claim, branch and checkout. Picking up a run that was already waiting,
or that a restart interrupted, asks first, so such a run waits the same way, and
so does one put back to be brought up to date with its target branch. A watching
`yoyo work` session, or whatever was carrying the run, goes on with the same run
once its item is added or joins, or epic mode is turned off, when a developer slot is free.

Such a waiting run holds back no member of an open epic over the files they
would both change. The scheduler starts the member anyway, and the member's
recorded reason for being chosen names the waiting run and the file they share.
The member usually lands first, and the waiting run, once it may go on, finds
its target branch moved when it comes to land: its change is brought up to date
with the member's, checked again and reviewed again before it lands, as any
change is whose target moved. `yoyo status` says, on the line for the waiting
run, each unfinished member it shares files with, the epic it is in, which
files, and the command that adds the waiting item to that epic, so you can
choose to let it go on sooner.

- A run that resolves a conflict with the team's branch waits the same way. The
  update asks about it at each check, and no further round is spent. If either
  branch moves meanwhile, its merge could not land: the run is ended, and the
  development manager's decision starts a fresh one once the item may start.
- A run that brings in a pinned outside file and has started carries on to its
  end. It holds no developer slot.
- A change in the merge queue carries on to landing, its review included, and so
  does an approved change a run is already landing.
- The attempt to bring a change the merge queue handed back up to date with its
  target asks before its run is put back. A run put back before epic mode was
  turned on is one already begun: it waits, with its slot given back and its
  attempt kept, before its developer is called.

Each start that asks and is refused is recorded, and so is one refused because
the named epics could not be read. There is one entry for each item and way of
starting it, in `not-started.json` in the product's state directory: the reason,
when it was first refused, and when it was last refused, which is brought up to
date at most every ten minutes while the reason stays the same. Recording one
spends nothing, and it is not a report. An entry is taken away when the item
starts, when it may start because you added it or it joined, when epic mode is turned off,
and, after the item closes, by the next [`yoyo reconcile`](../recovering-interrupted-runs.md).
A refused document has one entry of its own, whatever it answers, which a newer
revision updates. It is taken away when a run of the document starts or may
start, when the document is withdrawn, handed back or otherwise settled, and when
epic mode is turned off, and not because an item it answers closes.
A refused update of a target branch has one entry for that branch, however often it
is tried. It is taken away when the update is allowed and begins, or when none is
due.
A refused pass has one entry for each role, program manager and way of starting
it, with how many times it came due and was refused. Every entry of a role is
taken away when a pass of that role may start. Nothing is kept of the review of
unmet goals, of the reading of outside messages, or of the quick check after a
landing.
A refusal that could not be recorded is still a refusal: it says so in its
reason, and the failure is printed on standard error.

A document kept waiting this way is told about once. The first time the
harness finds one, it wakes the role that wrote it, or the Lead Product Manager
for a program manager's document, with the open epics and up to twenty of their
members, and records that pass on the document's entry in `not-started.json`,
so a restart never wakes it again. If that pass ends with the document still
waiting, you are asked one question, said to you directly once and handled by
the Lead Product Manager: its title, who wrote it and when, that it serves none
of the open epics, and whether to let it land now or keep it until epic mode
ends, with the two commands that answer it. The question is kept on the same
entry, so it is never asked twice, and no answer keeps the document waiting. A
newer revision of the document starts afresh.

You, or your assistant for you, answer with one command naming the document:

- `yoyo epic land <document>` lets it land now. Epic mode's hold is lifted for
  that one confirmed revision alone: the next time the harness looks at the
  documents waiting, its publishing run starts with the confirmed text exactly
  as written, with no new revision and no new confirmation. Epic mode stays on
  for everything else, the other documents kept waiting included, and a newer
  revision of the same document is held again.
- `yoyo epic keep <document>` keeps it until epic mode ends. Status and the
  Design Documents page then say it is kept by your answer, and name nobody to
  act; you are asked nothing more about it, and its writer is not woken about
  it. Its writer may still tie it to a member or withdraw it.

Each takes `--words` and is a person's act, refused to a process the harness
launched for a role. The answer is kept in a record of its own beside the record
of named epics, `epic-scope-document-answers.jsonl` in the product's state
directory, one line for each entry: the answer, with who gave it, from where and
when; for a document let land, a later line naming its publishing run and when
it started, written when the run's start is reserved and before the run is
handed the document; and a line saying when the conversation that wrote the
document was told your answer. The record is only ever added to: every earlier
line stays exactly as it was. A restart reads it, so it neither asks again nor
acts twice, and a start already recorded stays the one recorded. `yoyo epic
list` shows every answer, its run's start and when its writer was told. The
record of named epics itself, `epic-scope.json`, is left exactly as it was, so a
part of the product still on an older build reads it as before. Each confirmed
revision takes one answer, and a second is refused, naming the first.

The conversation that wrote the document is told which answer you gave the next
time the harness looks at the named epics, once; one mid-turn then is told at
the next look.

`yoyo status` says the mode under its four lines, and `yoyo status --json`
carries the same under `standing.epics`, with the sentence itself in
`mode_says`. A product that never named an epic is in goal mode and says `Mode:
goal mode; epic mode is off, so the factory works the whole backlog in priority
order`, as one that turned epic mode off does. The dashboard's main page says
the same sentence in its header, from the same reading. With epic mode on
status also says:

- how many ways of starting work do not ask yet, where there are any;
- each open epic, with how many of its recorded items there are, how many are
  open, and how many are done, running, ready and waiting, such as `5 members,
  2 open: 3 done, 1 running, 1 ready, 0 waiting`, and
  [where it stands](#where-a-named-epic-stands). The dashboard's main page
  shows each open epic as a card in its section Open epics, drawn from the same
  reading;
- each epic you ended and have not named again, with whether it was delivered first;
- how many unfinished items outside the open epics were admitted from a report filed
  during one of them. Each such report names the epic, and the items start nothing;
- how many ready items are outside every open epic, with when the first of them
  was refused a start where one was, and how many role passes were not started,
  since when;
- the documents kept waiting for the epics: each confirmed document whose
  publishing was refused because it serves none of the open epics, at most ten
  by name, each with its title, the role that wrote it, the day it was
  confirmed, and who has to act next, with how many more past ten. Who has to
  act next is the role that wrote it until that role's pass after the wake
  below has ended, and you after that, with the two commands that answer;
  once you have answered to keep it, it reads kept until epic mode ends, by
  your answer, and names nobody. The JSON carries them all under
  `held_documents`;
- whether the review of unmet goals and the reading of outside messages may
  start, and why not;
- each problem: an epic whose progress cannot be read, with the files; one whose
  runs are older than anything kept of its progress, which says the progress is
  missing (runs made while epic mode was off are not kept, so they count too); a call whose result cannot be known, which the development manager
  decides; an item in two open epics, naming both; a run stopped before its next
  step because its item is outside, an item that waits for one outside, and each
  item refused a start, with each way it was refused, why, and when first and
  last. The last two give the `yoyo epic add` command that adds the item, where an
  epic is open to add it to. Where several are and the item is below none of them,
  the command for each is given.
  Each refused document is there once too, with the items it answers and the
  commands that would add one of them, and each target branch whose update from
  the team's branch was refused, while no epic is open.
  The first ten problems are printed, with how many more there are, and the JSON
  carries all of them.

### Where a named epic stands

The state is worked out from the records each time, and the first of these that fits
is the one shown:

- **Cancelled:** you ended it before it was delivered.
- **Delivered, integrated:** every member's change is on the target branch and the
  check of the whole epic passed.
- **Delivered, handed over:** the same, with each change approved and at least one
  pull request still open for a person to merge.
- **Working:** a member is running or ready, the check of the whole epic is owed, or
  a role owes a step. Each step is named with the role that owes it. A piece that has
  not joined and is not judged yet, or is a question about scope, is one, until it joins,
  you add it, a role decides it is out, or it is closed. So is a piece that joined and
  whose text was changed with no reason given: the Lead Product Manager decides it.
- **Out of budget:** nothing is under way and the epic's budget refuses the next
  start. A member that is ready only because the budget refuses it does not count as
  ready for Working.
- **Waiting on the operator:** everything left waits on you.
- **Blocked outside the factory:** what is left waits on something else, such as the
  provider, the forge, another person or an item outside the epic. Anything that also
  waits on you is named with it.

When every member of an epic is done, status shows it Working with the check of the
whole epic owed, and the harness's scheduler then makes that check, even past the
epic's budget; while it is being made, status says it is under way. The check is made
by a new session of the reviewer agent that may change nothing, and an answer from any
session that wrote or reviewed a member, or judged a piece that joined, is refused. It
is given the epic's description as it read when you named it, the items you took out
with your words, each member's landed change and review, the target branch at one
commit, or each approved head where changes wait for a person to merge them, and the
results of the project's checks there. Those results come from a merge queue candidate
that landed as that commit, where it was checked with the same checks and every one
passed, or from the scheduled check of the target branch on it, where that ran the
same checks to an end. Otherwise the
harness runs the checks itself, in a checkout of their own under the product's state
directory, with the same limits as any other check; a check the machine ended is run
once more, and a failing check is given to the session as it is and starts no repair.
That run is written down in `epic-progress.json` before it starts, and a harness
stopped partway runs it once more.

The session is also given the test of each environment that passed in a run of a
member, or of an item you took out, such as the dashboard's browser test, where that
pass stands for the commit it reads. Where no such pass stands for it, because the
test's record names no commit, or because the test ran on an earlier commit and
something it covers changed since, the harness runs that test itself on the commit,
in a checkout of its own: the install steps the environment needs first, then the
test, under the test's own time limit and the machine's limit on how many of it run
at once. It is written down in `epic-progress.json` before it starts, the same way,
charged to the epic and made past its budget. A pass is given as a pass on that
commit; a failure, including a test its time limit stopped, is given plainly as what
the epic lacks and starts no repair; a test that could not run, such as one whose
install step failed, is run once more, and if it still cannot run the session is told
why. An environment whose test passed in none of those runs is not run. When a check
is made, its entry in `epic-progress.json` keeps the commit it read and, for each
thing the epic's description asks, one answer: met, with where it looked; taken out
by you, naming the item you took out; not met, with what is missing; or cannot be
told, with why. An answer of taken out may give the item's identifier alone or begin
with it, such as `<item-id>, its title`, and the identifier alone is kept; one that
names no item you took out is refused. A refused answer, including one from a session
that did some of the epic's work, keeps nothing of the answer but why it was refused:
status names it as the development manager's step with that reason, the harness files
her a report about it, and the check is not made again until she handles the report,
when it is made once more under the same identifier. A second refusal goes to the Lead
Product Manager the same way. Only where every answer is met or taken out is the epic's delivery written, with when
and on what evidence, and status then names each item you took out beside the
delivered epic, with your words. The call is written down before it is made, so a
harness stopped partway looks it up before making it again.

An answer of not met writes, beside that check, that one correction is owed for it and
what is missing, and status says the development manager owes the piece. She writes
it with a `create` whose parent is the epic, whose `epic_check` names the check, and
whose `epic_why` says in one sentence why the piece is inside the epic; the harness
refuses that where the sentence is missing, no correction is owed for the check, or one
has already been written, and otherwise writes the new item into the owed correction, and then adds a note to
the item naming the epic, the check and the commit it read. Where one of the project's
checks failed on that commit, the owed correction, status and that note also name the
file each failing test's output is kept in, with secrets masked, so whoever takes the
piece starts from the failure. The files of the checks run for a check of the whole
epic are in `epic-check-output` under the product's state directory, and only the latest
20 are kept. Only that link in
`epic-progress.json` makes a piece a correction: a note in the same words that no
owed correction names makes nothing join. The piece joins as she writes it, on the
`epic_why` she gives, or later by either role's `epic-piece` where a check of the harness's
own kept it out; [What joins a named epic](../choosing-what-the-factory-works-on.md#what-joins-a-named-epic)
has the whole rule. The check is owed again once the piece lands. A piece that is
closed, is no longer in the tracker, or is decided out by either role
before it joined gives nothing the correction owes, so it is no longer a question
about scope for anyone: status says the development manager owes a piece in its
place, for the same missing thing or evidence, and wakes nobody else for it. The
harness then lets her write one, keeps the earlier piece's identifier in the
correction, and never takes that piece for it again. Two rounds of correction start this way. A third answer
of not met owes no correction: it waits on the Lead Product Manager, who decides on
one more round or asks you about scope. What status says she owes names that check,
the commit it read and what it found missing. The pass that wakes her for it is given,
under the epic, every check made of it with the commit each read and what each found,
so the two earlier rounds are there too; the same list follows any role's read of the
epic by name, apart from the epic's notes, so how long the notes have grown never hides
it. An answer of cannot be told waits on you
where the description reserves the step for a person, and status and `yoyo epic list`
name each such step and what the check said of it. For anything else it could not
tell, the harness files the
Lead Product Manager one report for that check, naming the epic, the check, its commit
and what could not be told, leaving out the steps reserved for a person. A check that
owes both shows both: your step stays named beside her question and the correction
that follows it, and neither hides the other. The harness writes the report's identifier beside the check before
filing it. Her recorded handling of that report is her answer, and nothing else counts.
Until it is recorded, or while the handlings cannot be read, nothing is owed and status
names the step as hers. A handling that records that only you can act, for a reason on
your closed list, makes the epic wait on you for that step, and no correction is owed.
Any other handling owes one correction, naming the evidence as her handling's reason
states it and when the handling was recorded, and the development manager's piece
giving it joins in either of the same two ways. A member that was closed with nothing landed, or whose pull
request a person closed unmerged, waits on the Lead Product Manager until it is
admitted again, replaced by a piece that is done, or taken out with `yoyo epic remove`.
A member whose run ended complete with no change, and whose summary the reviewer
approved, counts as done. A closed member counts as landed when a commit the harness
recorded for any of its runs, the head the reviewer approved or the merge commit of its
pull request, is on its target branch in this repository, however it got there: through
the merge queue, merged on the forge outside it, or fast-forwarded by hand. That holds
for an earlier run of the item as much as its last, and for a run whose landing was
claimed as evidence, and status names the commit and the run, as `<member> is done:
commit <commit>, recorded for its run <run>, is on main`. Work that reached the target
only by a squash, rebase or cherry-pick the harness recorded no commit for cannot be
seen this way, and the member stays with the Lead Product Manager; the words an item
was closed with never count. For a pull request
somebody merged on the forge outside the harness, the commit the forge names as its merge
counts too, which is what a squash or rebase merge leaves on the target: the sweep that
asks the forge about pull requests records it, and asks once more about a merge it
recorded before it kept that commit. One whose pull request the forge reports merged,
where the target branch does not hold the commit it names, waits on the harness to
confirm that merge. A closed member whose work is a design or a ruling has a document
as its change, and counts as landed when a document that answers it has landed: one its
owner named in "answers" when writing it, tied to it since, or whose revision reason
names it by its first word. The run that published the document counts where a commit
it recorded is on its target branch, by the same test as a member's own run, or, in a
companion intent repository, where it recorded its landing. A document that landed
with no run of its own, because the harness found it already on the target branch or
you recorded it with `/landed`, counts through its conversation's record of that
landing. Except for a member a role's conversation carries, below, only the
document's first landing counts: a revision of a document already on the target
branch finishes no member, whatever it names. For a run in this
repository, Git says which commit first added the document's file, and that commit has
to be the run's own rather than one the branch held before the run began or before it
landed. In a companion intent repository, and for a document that landed with no run,
the harness's record of the write says it instead: written as a new document, with no
copy of it there. A retire finishes nothing either. Status names the document and the commit, as `<member> is done: its document
<document> landed on main as commit <commit>, published by run <run>`.
A member carried in a role's conversation is the exception: one whose executor,
recorded when the Lead Product Manager admitted it, names that role's conversation,
such as `conversation:architect`. Its work can only be documents that role writes,
so any landed write of that role answering it finishes it, a revision, a placement
or a retire included, whether the member was closed before or after the write
landed. A write that only placed or approved a document already there leaves its
changed line naming the earlier revision's item, so such a write answers the
member its recorded approval's reason opens with, as well as the items named the
ways above; a reason that mentions the member only later does not count. For a run, the role is the owner its publication record holds; for a
document landed with no run, it is the role of the conversation that recorded the
landing. A member marked with the bare `conversation`, from before markers named a
role, accepts a write of any management role. A write of another role still has to
be a first landing, and a member a developer carries stays under the first-landing
rule, so a revision of the architect's naming it finishes nothing. Status then says
`its revision of document <document>` in place of `its document <document>`. A document that
only covers the member's code, or answers only the epic, does not count, and nothing is
read from its text. A closed member whose only document is written and not landed yet
stays with the Lead Product Manager, and status names that document beside it. A
closed member that holds child items in the tracker
counts as done when every child is done in the same ways, at any depth, and status names
each child that is not. The children do not become members, start nothing, and do not
count toward the number that may join; the check of the whole epic is given each child's change with
its member's. A closed member whose work landed under another item counts as done
by a tie: the Lead Product Manager closes it with `delivered_by` naming that item, and
the harness first checks that the item is closed and has its own landed change on its
target branch, a commit its runs recorded or a landed document answering it, and that
the member is in an epic you have not ended. An item done only by a tie of its own, by
its children, or by an approved run with no change cannot deliver another, so ties never
chain. The tie is kept in `epic-progress.json` beside the entries, so ending an epic and
naming it again keeps it, and giving the same close on a member already closed records
the tie without closing it again. Status checks the tied item's change again at every
reading and names it, as `<member> is done, delivered by <item>, landed on main as
commit <commit>`; where that change is no longer on the target, the member is named as
closed without its change having landed, with the tie beside it. The check of the whole
epic is given the tied item's change as the member's, with the reason she gave. A closed
member whose whole work changes no file, such as a note a role wrote in its own
conversation, has no change that could land. It counts as done when a role's
conversation carries it, that role recorded it finished, and the Lead Product Manager
closed it with `"changes_no_file": true`. The harness refuses that, saying why and
closing nothing, on an item a developer run carries, on one retired without being done,
on one its role has not recorded finished or that she has sent back since, and on one in
no epic you have not ended. Giving the same close on an item already closed as done
makes the record without reopening it. The record is kept in `epic-progress.json`
beside the ties and belongs to that one closing: an item opened again and closed without
it is not counted. The words of a close reason are never read as the record. Status says
`<member> is done, and its work changes no file`, with who finished it, who closed it
and why, and the check of the whole epic is given the same, with what the role said when
it finished. For an
epic you ended, a commit on the target counts only for a member the
tracker had closed by then, because the commit does not say when it got there, and a
tie, or a record that the work changes no file, only where it was written by then. An item with an unanswered question that names it keeps its
epic from being shown as delivered. A question between roles that names it holds it while the
question is open, unless every work item the question names is closed, which holds nothing even
before the harness closes the question on its next maintenance pass. While its latest round is
not back it waits on the role asked; once that round came back, answered or failed, it waits on
the role that asked, which asks again or closes it. A member added after delivery, a piece that joined,
or a pull request closed unmerged opens the epic again, and status says when it had
been delivered. A state that cannot be worked out is said with why.

A piece that joined before a pull request was closed does not stand for that request's
member. An epic you ended counts as delivered where its recorded delivery and passed
check still counted then, every member was done, no directive or question to you
that names one was open, and no question between roles that names one was waiting
for its answer; one already answered held nothing, closed or not. When you were asked and answered is
read from the conversations' event logs, and a question whose time cannot be found is
left out. An ended epic keeps the state it had when you ended it: a merge, a question or
a run recorded later does not change it.

A record of the named epics that cannot be read is said there with the reason and
the starts refused. It is never taken for no record.
