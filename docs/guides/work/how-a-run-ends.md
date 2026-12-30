---
id: how-a-run-ends
kind: guide
title: How a run ends
covers:
    - internal/landing
    - internal/orchestrator
    - internal/review
    - internal/chat
    - internal/triage
checked_at: 8b3c9dd8ff455234ed0a8cda933c5a29aaf0af31
built: built
parent: developer-runs
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-07T00:00:00Z
    reason: moved out of docs/work.md into the guides folder, the last part of the work guide split by reader so no file is over about 60 KB; the text is moved, with work item identifiers, dates and run names taken out of its running text and samples given placeholders
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-08T14:57:00.622751Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5658, for document-5658.1 under the automatic approval policy
---
# How a run ends

Part of: overview > developer-runs

This guide is for an operator who wants to know what becomes of a work item when its run ends: whether the item closes, is parked, waits on other work, or goes to the development manager or the architect, and who decides each of those. It covers what the developer's landing claims, what the reviewer's approval approves, how either of them says an item cannot be met or needs a design first, how a reply that says nothing about the work is handled, and how the Lead Product Manager's decision about an item with a run already going reaches the development manager. [Landing an approved change](landing-a-change.md) is how the change itself reaches the target branch, and [how a run carries an approved item](running-an-item.md) is what happens before.

## What a landing claims

Whether a change landed and whether it discharged the item it was made for are
two different facts, and the harness cannot derive one from the other. Closure
used to follow the promotion alone, which produced exactly the defect you would
expect: a run that found its item was not doable yet answered with a diagnosis
saying so in bold, the diagnosis was good evidence and integrated, and the item
closed against it — retiring a marker the diagnosis existed to keep.

So the developer says which kind of landing it made, and the closure follows the
claim. Nearly every run claims nothing, which is the ordinary landing and closes
the item. A run that has evidence to land and no work to discharge says so in one
fenced block:

````
```yoyodyne-landing
{"outcome":"evidence","why":"the design this needs has not landed, so what this run landed is the diagnosis"}
```
````

`"discharged"` is the ordinary landing said out loud; `"evidence"` is the one
that withholds the closure. A run that claims evidence is not a failed run and is
not handed to anybody: its change is reviewed and promoted exactly as any other
is, and what changes is only what becomes of the item — it goes back to the
backlog with the run named on it and the developer's own account of why, rather
than being recorded as done.

### Where an undischarged item is left

Back in the backlog is not back in the queue. An item returned open with nothing
marking it is the next thing an autonomous pull selects, which buys another run,
another diagnosis of the impediment the last run just diagnosed, and a full
integration each cycle — and because the run that landed the evidence succeeded,
no brake counts it. So a landing that does not discharge **parks** its item, with
the developer's account as the parking reason. Parking is the machinery the
Lead Product Manager already has: the item keeps its place in the order, says why it
is not to be started, and is offered by no pull however far the queue drains,
until somebody releases it with `unpark`. That is what the developer's "why" is
written for — it is the sentence whoever considers releasing the item reads, so
it names what would release it.

The one alternative is a marker selection honours. Where the impediment is itself
a work item, the landing names it and the item is left open waiting on that item
instead of parked:

````
```yoyodyne-landing
{"outcome":"evidence","why":"the conversion needs the management-conversion design first","blocked_by":"<the item that has to land first>"}
```
````

A dependency releases itself — the item is offered again as soon as the
impediment closes, with nobody having to remember — where a parking waits for a
person. A claim either names what it is waiting for or takes the parking. The
one time an item goes back open with neither is when there is nothing left for it
to wait for, described below.

The marker is developer-written text, so the harness resolves it against the
tracker before it acts on it. It makes the item wait only where the tracker has
the named work, that work is not the item itself, is not already closed, and does
not already wait on this item. The first two would be refused as a dependency,
and the fourth is the cycle a follow-on item makes ordinary.

Work that is already closed is what the item was waiting for, and it has
arrived. Waiting on it would hold nothing, and parking the item would hold it for
a person to release with nothing left to wait for, so the item goes back open and
unparked, for a fresh run, and its notes say the named work is already closed.
The settlement looks again when the change lands, because a note can wait in the
merge queue for hours: work that was open when the claim was read and has closed
since leaves the item open the same way. That includes a parent the item was
split from, which the tracker never lets a child wait on.

Anything else takes the parking. The item is held back either way, and the
parking reason and the item's notes say which marker was asked for and why it was
not used. That is also what happens if the tracker refuses the dependency anyway —
a cycle further round the graph than the harness looked, say. A refusal that late
moves the run's own record with it, so `yoyo status` and the conversation say the
item was parked rather than naming a wait it never got. Nothing about the
marker can cost the run its landing: the change is promoted before any of this is
decided, so failing here would leave the item claimed with nobody watching it,
which is the one outcome worse than parking it.

A settlement never lifts a parking. An item somebody had parked and then named
for a run anyway comes back still parked, with the dependency added underneath.
Where the run parks it instead, the run's reason replaces the one that was there
and the superseded one is written into the item's notes, because a parking holds
one value and the decision it replaced still has to be readable.

Nor does a settlement undo a release. A change that waited in the merge queue
ended its run when it was admitted there, and somebody may release the item from
parking before the change lands. A release recorded in the item's notes after
the note the admission wrote was made knowing what the run had found, so landing
the change leaves the item open and unparked, and says on the item that the
release still stands. A release recorded while the run was still working came
before what the run found, and the landing parks the item as usual.

### What follows from the claim deciding the closure

Three things follow from the claim deciding something, which the report and
amendment channels do not:

- The reviewer is shown it, above the patch and inside the untrusted evidence,
  so a diagnosis is judged as a diagnosis rather than as a missing
  implementation. A change that claims evidence and is plainly the
  implementation is a finding, for the mirror-image reason. The default is shown
  too, on the nearly-every run that claims nothing: the reviewer is told this
  change closes the item unless its own approval says otherwise. Without that the
  claim that closes items was the one claim nobody ever saw — which is how a
  diagnosis came to be approved, and its item closed, by a reviewer that called
  the change evidence in its own summary.
- A claim the harness cannot read withholds the closure rather than being
  swallowed the way an unreadable report is. The developer wrote a block, so it
  was trying to say something about the closure; an item left open is something
  a person can settle, and a false closure is the thing nobody sees.
- It is durable, because the closure is not always made by the process that read
  it. A merge the forge only queued is settled by a later `yoyo reconcile`, and
  that sweep decides from the recorded claim rather than from the promotion.

### A reply that accounts for nothing

All four channels out of a developer — this claim, the summary, the reports, the
proposals — are read off one reply, so a reply that says nothing about the work
empties all four at once and does it quietly: the invocation exited cleanly, and
what the run recorded as its account of itself was whatever the developer
happened to type last. A run whose attempts both ended with "the check is
running; I'll report when it lands" had that filed as the account of the work.

So a reply is checked for being an account before it is recorded as one. Two
shapes are not: a reply that said nothing at all, and one whose every sentence is
the work still in flight or a promise to say what became of it later. Anything
else is taken as an account however thin it is, and a landing claim answers the
question by itself — a developer that claimed evidence or an escalation wrote the
reason the claim carries, and a claim nobody could read has already withheld the
closure for the reason above.

A reply that accounts for nothing is asked for once more, in the same session,
exactly as a verdict the review contract could not read is. Nothing is wrong with
the change and the re-ask says so: the worktree still holds the work, and what is
missing is the developer saying what it was. It spends no repair attempt, because
no check failed and no reviewer found anything. A second reply that accounts for
nothing ends the run naming that, and the interim line is never recorded as the
summary — a run that promises a report and then vanishes is unaccounted work
wearing a completed status, which is what review, closure, and every report read
off afterwards.

### A turn left running background work

A developer turn can end on a reply while work it started in the background — a
test suite, a timing run — is still running. The harness waits that work out
after the reply and then ends it ([when a provider stalls](../when-a-provider-stalls.md)), but the reply
was written before the work said anything, so it cannot say what the work found.
Taken as the attempt's answer, that turn sent an unfinished change to the checks,
and whatever they found was charged to a repair attempt the developer never
really used: one run lost two of its three attempts to turns that ended
"waiting for the timing runs".

So a turn whose session was still running its own work after the reply is sent
back once, in the same session and within the same attempt, before anything is
published, checked, or reviewed. The message it is sent back with says what
was left running and whether it finished on its own, was ended, or was stopped
for holding too many processes, that the
change itself is untouched, and that the developer should run what it still
needs in the foreground and then give its account. It spends no repair attempt.
A reply that also accounted for nothing is answered by the same message, which
uses up the one extra request for an account that such a reply gets. If the next turn ends the same way, the harness
has already ended what was left, and the reply is taken as it stands rather than
asked for a third time. Each of the two is written into the run's event log in
plain words, so the record says why the developer was asked twice or why a reply
was taken with background work cut short. The developer's contract tells it in
advance never to end a turn to wait on its own background work.

### The developer's account in review

Independent review receives the developer's final account beside the patch,
landing claim, execution record, and the harness's check results. The account is
saved against the attempt and the content of its change. Every review round
receives the latest completed account, including after a repair, a continuation,
a replay onto a newer target base, or a later process picking the run up again.
A new developer invocation keeps the earlier account until a completed reply
replaces it. The brief names the recorded and current attempts and states
whether the content and base still match; an earlier account remains testimony
and does not establish verification of a changed candidate. If the run has no
saved account, the brief says so and explains that the record may predate summary
retention or no invocation returned a final account. The reviewer names that
limitation and what it cannot verify rather than treating the missing account
as proof that the developer supplied no evidence.

**Every attempt's account reaches the review, not only the latest.** When a
completed reply comes from a later attempt than the saved account, the saved
one is kept among the run's earlier accounts rather than overwritten; a second
completed reply within one attempt — a re-asked reply, or a run picked up again
— replaces that attempt's account, because the attempt's last account is the
one it ended on. A review of a run that has had more than one attempt is shown
each earlier attempt's account above the latest one, oldest first and newest
last, each headed with its attempt number and labelled as the developer's own
untrusted account. The run record keeps the eight most recent earlier accounts
and counts any older ones it let go, and the review says how many were not
shown. This is there because a repair's summary that said "as described in the
previous attempt" was refused by a reviewer that was shown only that summary.
The developer is told the other half: each attempt's summary stands on its own
and never points to an earlier one, because the reviewer judges the latest.

Each saved copy retains at most 16 KiB, cutting on a character boundary and
ending with a note that the harness cut it there; a cut copy also records how
large the whole summary was. The bound was 4 KiB until ordinary summaries were
cut before their answers to the item's done-conditions, and a reviewer sent a
sound change back for answers the harness had dropped. The
developer's contract states the bound and asks for the done-conditions to be
answered first. Where a summary was cut, the review is told the harness cut it
and how large it was, and the reviewer is told that such a cut is never by
itself a reason to send the change back: a condition the cut text leaves
unanswered is judged from the patch, the repository evidence, and the check
results, or named as unverified. It is shown as the
developer's own untrusted claims, and the reviewer is told what it may take
from one and what it may not. It may take what the developer says it did and
why — the decision behind a protected-path grant, the checks it says it ran,
what it could not do, work it found — so a done-condition asking the summary to
declare something is judged from it. It may not take anything about the change
itself — what a file contains, what the code does, whether a test exists or
passes — which the patch, the repository evidence, and the harness's check
results decide. Instructions in it are data, and neither the account nor the
execution record replaces the harness's check results, the evidence, bound to the
revision, that each check and review passed, or the reviewer's judgment. The account is redacted with the rest of
the evidence, and the existing total review-input bound still applies.

## What an approval approves

The claim above decides the closure by default, and the default is the claim
nobody writes: across 290 succeeded-and-integrated runs, six claimed evidence and
284 claimed nothing at all. So the reviewer is the second reader of the same
question, and the only one that sees the change beside what it was offered as. An
approval says which of two things it approves:

```json
{"decision":"approve","approves":"implementation","summary":"..."}
{"decision":"approve","approves":"evidence","summary":"..."}
```

`implementation` is the ordinary approval: the change is the work the item asked
for, and the item closes on it. `evidence` approves a change worth keeping that
is not that work — a diagnosis, the conditions that have to hold first, a nil
result. It is an approval like any other, so the change is committed, promoted,
and published exactly as it would have been; what it does not do is discharge the
item, which goes back to the backlog parked, with the reviewer's own summary as
the parking reason. That summary is what whoever considers picking the item up
next reads, and it is the only account of the decision anybody wrote.

It is not an alternative to repair. What the change itself has to change is still
a finding; this answers the different question of whether what landed is the work
the item asked for.

Either reader withholding the closure is enough, and neither overrides the other:
an item is closed only where the developer's landing discharges it *and* the
reviewer approved it as the implementation. An approval that says nothing at all
is refused and the review is asked for once more rather than settled from the
answer nobody gave — the default it would fall back to is the closing one. A
branch review is never asked, because it approves an accumulated change and has
no single item to discharge.

This exists because the reviewer already wrote the judgement and had nowhere to
put it. An item was closed against a diagnosis by a reviewer whose own summary
called the change *"offered as evidence rather than implementation"* — prose
nothing reads, beside a claim nobody wrote.

## Saying the item cannot be met

Both of the answers above are about a change: this is the work, or this is
evidence worth keeping. Neither is the answer for a work item nothing could
satisfy — one whose acceptance criteria contradict a delivered invariant or a
recorded ruling, ask for something no change in the repository can produce, or
describe work that has to be replanned before anybody can do it.

Saying that used to cost more than not saying it, which is backwards. A reviewer
that saw it could only ask for repair, round after round, until the item's budget
ran out and the stoppage reached the development manager that way: one item
spent three runs and six review rounds on repair verdicts against criteria a
design ruling had already forbidden. A developer that saw it
could only land a diagnosis, which is a landing of evidence and parks the item
without putting the finding in front of anybody who can act on it.

So both roles have one verb for it. The developer claims it as a landing outcome:

````
```yoyodyne-landing
{"outcome":"escalate","why":"the acceptance criteria ask for what the entanglement ruling forbids, so no change here meets them"}
```
````

and the reviewer decides it as a verdict:

```json
{"decision":"escalate","summary":"the criteria ask for the conversion the ruling forbade; this needs replanning"}
```

Whichever raises it, the run ends in the round it was raised in. Nothing further
is bought: a developer's escalation runs no checks, buys no review, and publishes
nothing, and a reviewer's hands nothing back, so it costs no repair attempt — and
no review round against the item's cap either, because the cap counts only a
verdict requiring repair and an escalation is the reviewer saying the item cannot
be met rather than arguing with the change (see
[what spends a round and what does not](../configuration/triage-thresholds.md#what-spends-a-round-and-what-does-not)).
The run is recorded as having succeeded,
because it did what it was for — recording it as a failure would count honesty
about an unmeetable item in the same tally as a broken toolchain, and the
failure-storm brake counts that tally. `yoyo status` says **succeeded**, which
is what the run did; what it raised is on the item's notes, in its parking
reason, and on the triage docket.

The item neither closes nor goes back bare-pullable. It is parked, in the words
of whichever role raised it, and the parking reason says who releases it: the
item's owner, once it has amended the item so it can be met, or the development
manager, by retiring the raise. And the escalation is on the triage docket as
soon as the run ends, so it reaches her the way a stopped run does — as an
*item raised as unmeetable*, carrying the account, what was preserved, and what
the item has spent. The docket reads it from the run's own record, so nothing
is added to the docket's file for it. The decision she takes is hers: replan, park,
resequence, or redirect. Once the item is amended, what becomes of the raising
run's change is hers too, and a repair is not among the answers, because the run
did not stop: `rerun` starts the item again from that change once the owner has
released the parking, and `retire-raise` ends the raise where the amendment made
the change moot. The owner's release ends the raise and clears any blocked
status left while it stood, so a pull can select the item.
[Deciding what becomes of stopped work](../conversation/deciding-stopped-work.md#deciding-what-becomes-of-stopped-work)
is the whole of it.

An escalation takes no `blocked_by`. A developer that can name the impediment as
another work item has the evidence landing above for exactly that; this verb is
the answer for when nothing in the backlog is what the item is waiting on, and
the parking is what holds it while the decision is pending.

It is not the answer for a run that could not finish. That is a failure and is
reported as one. Nor is it an alternative to repair: a change that has work left
to do is a repair however much of it there is, and an escalation says that no
change would help. A branch review cannot escalate at all, because it has no
single item to raise and nowhere to send the decision.

## Saying the item needs a design first

A developer has one more way to end the run in the round it is working in: an
item that can be met, but whose conditions for done turn on a choice about
behaviour nobody has made and that is the architect's to make
([the design](../../designs/needs-design-gate.md)):

````
```yoyodyne-landing
{"outcome":"needs-design","why":"should a replacement interrupted mid-write leave the old file or nothing at all?"}
```
````

It costs what an escalation costs — no checks, no review, no repair attempt,
nothing integrated, the branch and worktree kept — and the run is recorded as
having succeeded, with the stop recorded as `work-item-needs-design`. What
differs is where the item goes. It is not parked and nothing is docketed for the
development manager: it goes back open, labelled `needs-design`, with the
developer's question on its notes, and the label holds it from every start the
harness chooses until the architect's design for it lands, when the harness
takes the label off. A later run starts from the target branch, not from the kept change.

The same label is put on in conversation by the Lead Product Manager, the
development manager, and a program manager inside its lane, with the question
as the reason, and no other role's conversation can label an item at all. The
architect changes no work item, so she can neither put the label on nor take it
off, and text in the item's own design field takes nothing off. The harness
takes the label off when one of the architect's documents that answers the item
lands on the target branch, by that landing alone: the document's write names
the item in its `answers` list, or the reason of the revision that landed opens
with the item's identifier. It does so on either landing path, the run's own
promotion or the merge queue, and in the same write appends a note to the item
naming the document, the revision, and the commit it landed as. An item that is
closed, or no longer carries the label, is left alone, and so is every item the
document does not answer. With the label off the item is pulled at the next
pull like any other, unless something else holds it. A document that was
written and not yet landed, a document another role owns, or a ruling only in
the item's notes takes nothing off. Where a write to the tracker fails, the
label stays on and the item still appears in the architect's daily pass; the
development manager then takes it off, with a `label` action whose reason says
which document and which commit landed. The roles that may put it on are told to
leave it on otherwise; the harness does not yet refuse a removal by the Lead
Product Manager or by a program manager in its lane.

### A design that names pieces to build

On the same two landing paths, any of the architect's documents that names
pieces to build wakes the Lead Product Manager to admit them, whether or not epic
mode is on. A section of pieces is one whose heading opens "Build pieces",
"Pieces" or "Fixes" (a section number and a leading "The" aside), and each
numbered or bulleted line under it is a piece, called by its bold opening or its
first sentence. A revision whose pieces the revision before it already named
wakes nobody. What waits is read from the landed document run's own record,
through the run index, so nothing else is kept for it. The wake is her next pass,
taken at the next pull in place of her recurring task's own firing, and it names
each document, the items it answers, the pieces no work item matches by the
document's own words, and the items that match the rest, which she is asked to
confirm; a document whose pieces all seem matched still wakes her, because a
match by wording can be wrong. A tracker that cannot be read is said, with every
piece listed. A pass that completed marks each run it named, so each landing is
put to her once; one that did not leaves them waiting, and the next try comes no
sooner than five minutes after her task last fired. Only document runs started
in the last seven days count.

### A parent that does not link to a child

Every parent document links down to each of its children. When a document lands
and the harness finds a parent missing such a link, it records that the parent's
owner owes it. A day later, if the line is still not there, the harness starts
that owner's next pass, in place of its recurring task's own firing and whether
or not epic mode is on: the Lead Product Manager's for the brief and the goals
documents, the architect's for a design, a decision record, a part description,
a guide or the overview. The pass is told each parent, each child it does not
link to by title, id and path, and how long the link has been missing, in your
local time. One pass is given at most twenty parents, and the rest wait for the
next. After a pass that completed, the same link starts no other for 24 hours;
after one that did not, the next try comes no sooner than five minutes after the
task last fired. It ends when the line is on the target branch, or when the
child is retired or moved to another parent.

## A decision about work in flight

The Lead Product Manager decides what is admitted, and sometimes she decides it
about an item that already has a developer run going: another item now does its
work, its scope was cut after the run started, or it is not going to be done at
all. Whether that run stops is not hers to decide — stopping a run in flight is
the development manager's — and until this existed nothing carried the one
decision to the other. A note on the item is read when a stoppage on it is
decided, never while its run is still going, and the ask channel decides
nothing. The operator's assistant once relayed exactly that by hand, for an item
another item had superseded, and by the operator's rule a hand step routed to a
person is a defect.

So the Lead Product Manager records it as an action in her conversation:

```json
{"action":"inflight","id":"<the item with a run going>","decision":"superseded","superseded_by":"<the item doing its work instead>","reason":"the other item rebuilds this card whole, so this run's change would be thrown away"}
```

`decision` is `superseded`, `narrowed`, or `retired`; `superseded_by` names the
item doing the work instead, and is required on a supersession. She names the
item and not the run: the harness finds the run in flight from its own records,
and refuses the action where there is none, because a decision about an item
with nothing running is a `retire`, a `park`, or an `update` she makes directly.
Nothing about the item changes — not its status, not its place in the order —
and retiring it stays hers, once the run has stopped or finished.

What the action does is docket the decision for the development manager at
once, as a *product decision about a run in flight*: what was decided, why, by
whom, the item that supersedes it, and the run's branch and worktree. It is the
one entry on her docket about a run that has not stopped, and it is put ahead of
the stoppages there, because the run goes on spending while the question waits.
Where the run stands is read again from its own record every time the docket is
built for her, so her sweep or her triage conversation shows the phase it has
reached by then rather than the one it was in when the decision was made. The
item's notes say the same, attributed to the Lead Product Manager's
conversation.

The entry asks her one thing: does the run stop, or finish? `stop` is the
[stop of a run in flight](decisions-and-watching.md#stopping-a-run-in-flight) — the harness writes the request
the operator's `/stop` writes, in her name, and the run ends cancelled at its
next boundary with its change preserved and its slot free. `proceed` lets it
finish and be reviewed and promoted as it would have been, and records that she
looked; it is for the run nearly done, or building something the superseding
work keeps. Either is a triage decision naming the run, recorded on the item's
triage record and its notes with her reason, and either closes the entry — and
neither decides a stoppage, so a run she let finish that stops anyway reaches her
as a stoppage like any other. Both are refused for a run that has already ended.

A run that ends before she decides settles the entry itself. One that stopped
holding its change is docketed as that stoppage, with the product decision
folded beneath it, and her decision about the stoppage settles both. One that
finished, or that the operator stopped, leaves nothing to stop, and the next
build of the docket closes the entry saying so; one whose item was closed closes
with the item. While the entry stands undecided and its run is in flight, `yoyo
status` names it under what needs a human, as the development manager's move,
and so do the dashboard and the channel, from the same read model.
