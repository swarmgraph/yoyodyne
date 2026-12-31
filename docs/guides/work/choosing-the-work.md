---
id: choosing-the-work
kind: guide
title: Letting the harness choose the work
covers:
    - internal/orchestrator
    - internal/backlog
    - internal/readiness
    - internal/humangate
    - internal/beads
checked_at: 41424b1de5396ad14cfec1a19ef4f17ae858f2a0
built: built
parent: backlog-order-and-scheduler
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-26T06:19:31.840661Z
    reason: 'A person''s check found the guide untrue: it said a run that fails inside its own process never has a blocker. A run refused over commit history the harness does not recognise as its own ends failed and, while it holds its claim, writes a blocker on the item (internal/orchestrator/harnesshistory.go). The paragraph now says that exception; the rest of the section is unchanged.'
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-26T06:19:31.840661Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 91, for document-91.1 under the automatic approval policy
---
# Letting the harness choose the work

Part of: overview > backlog-order-and-scheduler

This guide is for an operator who lets `yoyo work` pick the next item rather than naming one, and wants to know why it picked what it did: which items it reads as ready, how it claims one whose status says blocked, what holds an item back and what releases it, how free developer slots are filled, and what it records about each choice. [Carrying out decisions and keeping a session watching](decisions-and-watching.md) carries on from here with what a pass does besides choosing, and [how a run carries an approved item](running-an-item.md) is what happens to the item once it is chosen.

## Pulling ready work

`/work <id>` and `yoyo run <id>` are you naming an item. `yoyo work` is the
harness choosing:

```sh
./bin/yoyo work                 # drain what is ready
./bin/yoyo work --limit 2       # start two runs and stop choosing
./bin/yoyo work --watch         # stay open, pulling work as it becomes ready
./bin/yoyo work --json
```

It reads the admitted work in the order the Lead Product Manager set, works out which
of it can be pulled, and starts as many of those at once as
`execution.max_concurrent_developers` leaves free — which is `1` until you raise
it. Each run is [the run you get by naming an item](running-an-item.md): its own branch, its own worktree, the same checks,
the same independent reviewer, the same serial promotion. The command returns
once every run it started has ended.

Which items those are is asked of the records rather than of the item's status.
For open work it is the tracker's own ready list, because a blocker lives in the
tracker's dependency graph and a status listing does not reliably carry one. For
work at status `blocked` it is that item's own blocking dependencies, because the
ready list is computed from the same status field and so can never offer it. That
distinction is the fix for a specific failure: a status is written when work
stops and nothing rewrites it when what stopped it clears, so once forty-one items sat at `blocked` with every dependency they had already closed —
two-thirds of the backlog, two p0 items among it — and the line was idle for a
morning with nothing saying why.

One open item is pulled although the tracker's ready list leaves it out: a child
that every waiting parent above it waits on itself. That is the rebuild the
development manager files under a stopped item and then has the item wait on.
The tracker holds every item under a waiting parent back with it, so it would
hold the rebuild until the parent stopped waiting, and the parent waits until the
rebuild closes. The queue offers such a child where it records no blocking link
of its own that is not plainly closed, and where every parent above it, up to the
top, is still in the backlog. A child whose parent waits on anything else, or
whose chain of parents passes through one the backlog does not hold, is left as
the tracker holds it.

## Claiming an item whose status says blocked

**The claim makes the same reading.** The tracker's own claim refuses a `blocked`
item on the status field alone, so releasing those items made every one of them
selectable and unclaimable at once: one of them was dispatched twenty-nine times in two days, each run dying at the claim before it took
anything. So a claim the tracker refuses for the status re-reads the item, asks
what it actually waits on, and — where that is nothing unfinished — clears the
stale status, recording in the item's notes what it is doing and what was
refused. An item that really does wait on unfinished work is refused with that
work named, so the run's record says which of the two it was. Re-reading under
the claim also settles the case where the item's state genuinely moved after it
was selected: what is judged is the state that is then claimed.

The write is not the clear; the read that returns `open` is. After the write the
claim reads the status back, up to five times a second apart, and takes the item
only on a read that returns `open`. A claim once recorded its clear as made and the tracker refused the claim that followed on the
same status, so the re-run tripped on its own correction. A claim the tracker
still refuses on the status after a read returned `open` is retried on a later
read within the same bound rather than ending the claim: two recorded re-runs on consecutive days cleared the status, read it back, and were refused the claim with `issue not
claimable: status blocked`, and each item was claimed only by a later pull. A
clear no claim within that bound is taken on is reported as unconfirmed, with
the status the tracker returned and how many claims it refused, and never as
cleared; a note saying so is appended to the item, and the item is left for the
next pull rather than claimed. Either way the run's record says which of the
three endings the clear had — confirmed on the first read, confirmed on a later
one, or never confirmed — with the refused claims counted beside it, and `yoyo
status` prints it on the run.

So the order is always the same: the claim bd refused on the status, then the
clear, then the status read back, and only then the claim. Both writes are
recorded on the item. The clear's note quotes the refusal that came before it
and says so, ahead of saying that the claim waits on the read back; once the
claim lands, a second note says which read returned `open` and how many claims
bd refused after it. A claim that still cannot be made after the clear is
refused with that order spelled out first — the refusal, the clear, what the
reads returned, whether any claim followed — and bd's own words after it. A reviewer once read the old note, which quoted
bd's refusal after promising a claim, as bd refusing the claim that followed the
clear, when the claim had in fact landed.

**This is the same claim on every path that starts a run.** A pull choosing the
item, you naming it with `yoyo run`, and the harness carrying out a re-run the
development manager recorded all claim through it, so a re-run carried out
against an item at `blocked` clears the status, confirms it, and claims the item
on the pull that cleared it, under the same bound and with the same account on
the item and the run. The carry-out reads the item before it claims its re-run,
and accepts `blocked` there because the claim is what corrects it. **A lost claim
spends nothing.** A fresh run whose claim of the item still fails — refused by
the tracker, or a clear no read confirmed — ends before it took the item, so it
cut no worktree and asked no agent anything. The stoppage's re-run is given back
rather than spent on a run that never held the item: the run's record says it
died before claiming, the item's notes say the re-run was given back and the
decision still stands, and the next carry-out of the same decision starts a
fresh run. A fresh run cancelled or out of time before it took the item is given
back the same way. One decision is given back like this for at most three fresh
runs: the third is given back too, and then the harness stops carrying the
decision out and the item stays held for the development manager's next
decision ([`claim-lost-repeatedly`](../run-stops/causes-and-refusals.md#decisions-the-harness-refuses-to-carry-out)),
so a claim the tracker keeps refusing does not start a short run at every pull.

## What holds an item whose run stopped

What still holds a blocked item back is a **hold**, which is the harness's own
durable record rather than a field: a run that stopped on the item and whose
change is still on a branch or in a checkout, a stoppage put in front of the
development manager that nobody has decided about, a stopped run about which
she has recorded a decision the harness has still to carry out, or a run that
integrated the item's change and could not finish publishing it. Whether a
stopped run's change is still there is looked for in the repository as the hold
is read, not taken from the run's own removal flags — a flag is a field
something has to remember to write, and the Lead Product Manager's repair once cleared an item on one while the item's own notes still said the
run's branch and worktree were checked and there.

**The same look is what every surface says preservation from.** The hold, the
[claim audit](../why-work-is-not-starting.md#claims-with-nothing-working-on-them) and the note a
release writes on the item, the triage docket entry — as the run stops, and again
each time the docket is built into the development manager's context — `yoyo
status`, `yoyo cost`, the Slack sink, the dashboard's item card, and the
repair, re-run, and integration-resume guards all ask the repository for the run's
branch and checkout at the moment they write, and each says which it found and
when: `checked and there`, `checked and NOT there`, or `not checked` with the
reason. Preservation is a fact of the repository, not of the removal flags: a branch
or checkout still there is preserved work even when the flags say it was removed,
and flags saying it was kept do not make a missing branch or checkout present.
A guard that finds nothing names the branch and checkout it looked for; a look
that fails says it could not check rather than declaring the change removed.
A decided repair of a run stopped at either check time limit continues the same
run at its checks on the finished change, recording the grant as carried out
without another developer attempt or review round for the continuation. Once a run's flags said its artifacts were gone and the claim audit released its item saying only that nothing was working on it; the development
manager crossed the item's re-run cap reasoning the run had preserved nothing,
while its branch held the approved change. A release written before the audit
looked is corrected by the convergence sweep, which appends to the item the
branch it found standing, once.

**A run that ended `failed` holding its change is held exactly as one that ended
`stopped` is.** The two look different in a listing and are the same fact to a
reader: a run that fails inside its own process ordinarily hands nobody a
blocker — the harness may yet resume it, and a blocked item is one it would
refuse to resume — so its record ends `failed` with no blocker on it while its
branch sits there exactly as a stoppage's does. One kind of failed run does
write a blocker: a run the harness refuses over commit history it does not
recognise as its own ends `failed`, charges nothing against the item, and, where
it still holds its claim, blocks the item with a note for the development
manager naming the run, its branch and its worktree. The branch is preserved in
that case too, so the hold reads it the same way, and the blocker is not what
holds the item. Reading only the blocker is what once cost an item a second run: its run's change was
approved and then stopped short of `main` by a tracker read that timed out, and
the pull found nothing holding the item. The [claim
audit](../why-work-is-not-starting.md#claims-with-nothing-working-on-them) reads the same endings
and leaves such an item's claim alone for the same reason.

**A run that ended `timed out` at its checks is held the same way.** Whether
the whole stage reached `execution.check_stage_timeout` or one check reached
its own `execution.check_timeout`, the check is unfinished rather than failed,
the finished change is kept on its branch and in its worktree, and the stop is
docketed as the run ends, naming the check and the limit that stopped it. The
claim audit leaves the item's claim alone, so no fresh run starts over the
change. The harness continues the same run at its checks at the next pull with
a developer slot free, under the same intake, pause, item, and worktree
conditions for either limit; it invokes no developer and spends no review
round, repair grant, or re-run. Only the check that did not finish, and any
not yet run, run again; a check that already passed on the same change keeps
its result. On one candidate the unfinished check is run again at most twice, within three times the check's limit in all, and both bounds are
shared by every path that runs them again and survive a restart. Once either is
spent the change stays held and the stop is the development manager's
decision. Waiting never makes an unfinished check pass. [What a check stage may
cost](../checks-and-review-limits.md#what-a-check-stage-may-cost-and-where-the-whole-suite-runs)
has the whole of it.

None of these is released by a pass deciding to. Releasing a stoppage would start a fresh run on top of a change that is still
there, and releasing an outstanding publication would start one over work the
promotion has already put on the target branch — which is what one item [cost](../recovering-interrupted-runs.md), three developer runs and three reviews each re-deriving that the change
was already on `main`. So a hold is lifted only by the development manager
deciding the stoppage, by her decision being carried out, by the escalation
being answered, or by the publication being settled — at which point the records
stop saying the item is held, and it becomes pullable without anybody having
edited its status. The first and the third are a person's. The second is the
pass's own: a repair, a re-run, or a merge re-arm she recorded is fired at the
next pull, under the checks [carrying out her decisions](decisions-and-watching.md#carrying-out-her-decisions) names, and the hold goes with it
— so an item awaiting carry-out waits on an interval, unless a permanent
refusal requires her to record a new decision. The fourth is
[`yoyo reconcile`](../recovering-interrupted-runs.md)'s: every sweep
asks the remote again whether it carries a publication the record says is
unfinished, and where it does — a merge that landed among others, a dropped merge
somebody then made by hand, a consumed branch somebody removed — the sweep
finishes the record, and the hold, the heartbeat's count, the item's
`Publication outstanding` line, and the docket entry all stop with it. A pass
that cannot read those records holds every blocked item rather than releasing
work whose hold it could not see.

The claim clearing a stale status is the harness meeting one; the Lead Product
Manager corrects them deliberately, in her own pass over the queue, along with
dependencies on work that closed and attributions the goals no longer state. She
is refused by the same holds and reads them from the same records, so an item
held after a stopped run is reported with its reason and left alone there too. What that
looks like from the conversation is
[backlog state that has stopped being true](../conversation/proposals-and-the-backlog.md#backlog-state-that-has-stopped-being-true).

## Filling free developer slots

Capacity is enforced where a run is reserved rather than by the scheduler, so two
of these, or one of these and a `yoyo run` beside it, share one limit rather than
getting one each. A run that loses the race for the last free slot is reported as
declined and the pass exits zero: that is two schedulers doing exactly what they
should, not a failure.

**A slot freed by any run is refilled at the next poll**, whatever else is still
in flight and whichever process hosted the run that freed it. A watching session
with a slot free, or with every slot taken and any of them held by another
process's run, waits for whichever comes first of one of its own runs ending and
`execution.work_poll`, and at each poll reads the limit again against every run
in flight wherever it runs. Only a session whose every slot is held by its own
runs waits for one of them to end, because then nothing else can change its
answer. Before it does, it reads those runs' records again: a run that ended
while the pull went on, its change admitted to the merge queue above all, is
named in the watch log and the session pulls again at once. A session once did not refill: two of three runs ended early,
the pulls they woke found nothing they could start at that moment, and the
session then waited only on the third run — so two slots stood empty for over an
hour beside twenty-nine ready items. The same stall held a full session's slots
that another process's runs held, which a bounded drain makes the ordinary case:
when those runs ended, the session did not notice until one of its own did.
Every poll that starts work says in the watch log how many slots it filled, of
how many it found free, and how many of the session's own runs were already in
flight beside them, and which slots freed since the last poll and whose runs
held them — `filled 1 of 1 free developer slot, beside 1 run this session already
had in flight; …; 1 developer slot freed since the last poll: run-… over <item>, another process's run` — so a slot left empty is visible there
rather than inferred from the silence.

## What keeps an item out of a pass

Fourteen things keep an item out of a pass, and the pass accounts for them at two
different grains. The first eleven are named against the item, because nothing
else would report that this particular item was passed over; the last three are
facts about the pass rather than about any one item. The
[scheduling guide](../configuration/scheduling.md#scheduling-ready-work) lists the same
fourteen in the same order, and a test fails when the two lists differ:

<!-- selection-rules: the same names, in the same order, as docs/guides/configuration/scheduling.md; internal/doclink/selectionrules_test.go holds them together -->
1. **An unresolved directive** withholds the item until a person resolves the
   directive, and is named in the directive's own words.
2. **Unfinished children that carry its execution** withhold a container while
   any child it was broken into is queued, blocked, or claimed, and release it
   once the last of them leaves the backlog.
3. **A race with work in flight** withholds an item that shares an epic
   decomposition or files with a run in flight, and releases it at the first
   pull after that run ends. Files alone never hold a priority-0 item behind a
   run over less urgent work, nor an epic member behind a run waiting because
   its item is in none of the epics you named.
4. **A conversation executor** withholds an item whose `executor` names a
   persona conversation from every developer run; nothing clears it, and what
   moves the item is somebody opening the conversation it names.
5. **Parking** withholds an item the Lead Product Manager parked however far the
   queue drains, and only her `unpark` releases it.
6. **The needs-design label** withholds an item labelled `needs-design` from
   every start the harness chooses until a document in docs/designs naming the
   item lands and the label comes off, which the development manager does by
   hand for now; a run already going on the item carries on, and one you name is not held.
7. **A hold** withholds an item whose stopped run left its change on a branch,
   or whose publication did not finish, until the development manager's
   decision is carried out, the escalation is answered, or `yoyo reconcile`
   settles the publication.
8. **A step only a person can take** withholds an item that declares a
   `human-gate:` nobody has recorded taking, and only a person's
   `yoyo gate record <name> --for <item>` releases it; closing an item never does.
9. **An item in another factory that is not live** withholds an item whose
   description has a `waits-on-factory: <factory>:<item>` line until that
   factory answers `yoyo item live` with live; a factory that cannot be read,
   is too slow to answer, or is named on another machine keeps it held, and
   only the live answer releases it.
10. **A prerequisite the tree does not meet** withholds an item that pinpoints
   code the repository no longer has, or says in its own words that something
   must land first; a pinpoint releases it when the code lands, and a sentence
   when the item is amended or the dependency recorded.
11. **A label another slot prefers** withholds an item every free developer slot
    walked past for its preferred label, and the next slot with no preference to
    come free — or the preferring slot, once its label's work is exhausted —
    releases it. A priority-0 item carrying none of a slot's labels is walked
    past like any other while that slot has its own labelled work ready,
    whether or not the slot is marked dedicated, with no exception after a wait.
12. **The tracker not calling it ready** withholds an item with unfinished
    dependencies or a status that is not open, and the tracker's own readiness
    releases it.
13. **A run already in flight for it** withholds the item while that run lasts,
    and the run ending releases it.
14. **No free developer slot** withholds everything once the slots are taken,
    and any run ending releases one.
<!-- /selection-rules -->

The children rule is there because a decomposed epic and the child that does
its work are both reported as ready to pull, so a scheduler that did not know
the difference would buy the same change twice — two developers rewriting one
file, the second of them guaranteed a conflict at integration. A race is
sequenced behind the run it would have raced rather than started beside it,
with that run and what the two share both named. A conversation executor is
passed over with what carries the item named, which the paragraph after next is
about, and a parked item with the parking reason named, which the paragraph
after that is about. A **held** item — a stoppage whose change is still on a
branch, one nobody has decided about, or a publication that did not finish over
work already integrated, in the sense the hold paragraph above gives it — is
passed over with the hold named. A stoppage nobody has decided about is, like
the parking, not a wait for anything and will not clear on its own; one she has
decided into something for the harness to do — a repair handed back, a re-run, a
merge re-armed — is a wait on the pass carrying that decision out, which the next pull
does unless a check stops it — and a check that stops it is written onto the item
and her docket rather than left silent. An unfinished publication is the other
hold that is a wait: the next `yoyo reconcile` re-asks the remote, and a merge
the forge has since made — queued and then landed, landed among others, or made
by hand after a drop — settles on that sweep with nobody acting, while a merge
the forge dropped and nobody has made stays the development manager's to decide. A stoppage is passed over
as one of four things rather than one, because what each waits for differs: an item **awaiting a decision** is the development manager's to settle,
and one **awaiting carry-out of a decision** is one she has settled into one of
the three decisions that buy another attempt — a repair, a re-run, a merge
re-arm — which the harness has not yet acted on. One she decided to leave is
**waiting on work the development manager decided to wait for**, naming the item,
or **waiting until a time the development manager set**, naming the time, and
nobody owes a decision about it meanwhile. A wait on the stopped item's own
parent, or an item above it, can never end, so that item is awaiting a decision.
A stoppage she settled by waiting, re-scoping or escalating leaves the harness
nothing to carry out, so it is not in that wait.

An approved change the environment stopped short of its promotion — the
[integration stop](landing-a-change.md#integrating-an-approved-change) — is in the second
wait without her having decided anything, and that is deliberate rather than a miscount: the reviewer decided,
the environment got in the way, and what the item waits on is the harness
resuming the promotion with `yoyo triage resume`. Where what stopped it was the
tracker, GitHub, or the network not answering, the harness resumes it by itself
once they answer, and the hold says that instead of naming a command, with what
its last try was waiting for and when. Where the merge queue let the change go
for something that says nothing about it, the harness resumes the run by itself
from its kept commit in the next free developer slot, and the hold says that.
Where she decided to wait, the harness resumes nothing, and the hold says what
the wait is on.
The hold names the verb or the harness's
own resumption, and
it names it first, ahead of what was found of the change, so the part that says
what to do survives a rendering that cuts the reason to a line. The development
manager's docket says the same thing on the same stoppage, because an item given
two next movers is a disagreement only you could settle. Both say it only while
the run's branch is there, which the resume needs and which both ask the
repository for: once it is gone the stop is held exactly as any other stoppage
is — held while its worktree survives or a decision about it stands, and let go
otherwise — and the hold and the docket both say the branch is gone and that a
re-run is the way on, naming the development manager, the harness where her
decision is waiting to be carried out, or — where the hold has let the item go —
the next pull. The
[claim audit](../why-work-is-not-starting.md#claims-with-nothing-working-on-them) reads the same
look and gives such a run's claim back once branch and checkout are both gone, so
where nothing is decided the pull and the audit both let the item go; where a
re-run is decided the hold is the harness's carry-out, which takes a claim of its
own, and neither names a resume. Where the development manager asked for the
merge to be finished and the harness set that request aside, because the item
closed since or another item carries its work, the hold and the docket both say
the request was set aside and give the harness's reason, and neither names
`yoyo triage resume`, which is the request it declined. The item stays held in
the second wait, so nothing pulls it fresh beside the item that carries its
work, and nothing about it is the development manager's to decide.
Reporting both as a single class is what made thirty-three already-decided items
read as a decision backlog for days. And an item **the tree is not ready
for** — one that pinpoints code the repository no longer has, or that says in its
own words that something has to land first — is passed over with the unmet
prerequisite named and routed to the development manager's docket, which the paragraphs
below on the unready tree are about. And an item every free developer slot
**walked past for its preferred label** — an unlabelled item ranked above the
labelled one a preferring slot pulled, with no slot preferring nothing free to
take it — is passed over as **left for another developer slot** rather than as
deferred, naming the slot and what it pulled ahead of the item: it waits on
nothing about itself, and the next slot with no preference to come free takes
it in the order, or the preferring slot does once its label's work is exhausted.
[A developer slot that prefers a label](../configuration/scheduling.md#a-developer-slot-that-prefers-a-label)
is how a slot comes to prefer one. And an item **held by a step only a person
can take** is passed over with that step named and with what records it, which
the last of the paragraphs below is about. The other
three — nothing reporting an item as ready, a run for it already being in
flight anywhere, and no free slot — are facts about the pass rather than about any
one item, so that is how they are reported: the stop reason says which of them
ended the choosing, and
a pass that got as far as reading the queue prints how many items were admitted,
how many of them could be pulled, and how many slots were taken. Counts
rather than a list, deliberately — a line per unready item would be a line per
backlog entry on every pass, which is how a listing stops being read. A pass that
stopped before reading the queue at all, because you were holding intake or the
machine was already full, says nothing about the backlog rather than reporting
zeroes it never looked up.

Sequencing is a wait rather than a refusal. Two
items race when one is the epic the other was broken out of, or when the files
they will change overlap. Being filed under one epic is deliberately not a
third: an epic is as often a heading the backlog is filed under as it is one
piece of work broken into several, nothing structural tells the two apart, and
counting every pair of children as a race held most of the queue behind
whichever of them started first — 29 of 109 unfinished items behind one epic on one reading. What a real decomposition's children share is caught
by the surfaces below, which read what the items say rather than what their
filing implies.
An item says which
files those are by naming them after `conflict-surface:` on a line of its own, in
its title, description, design guidance, or acceptance criteria — the fields
somebody authored, not the notes the harness appends each run's record to. Only
an entry that can be a path counts on that line, so two items whose lines share
only ordinary words such as "the" are not held behind each other, and a line with
no path counts as no line; the role that wrote it is told which words were left
out. An item that declares nothing has those same fields read for the files it plainly
names. That inference is deliberately narrow, taking a path with a separator and
an extension on the end and nothing else: a surface invented out of prose holds
unrelated work back, and unrelated work running at once is what the concurrency is
for. A path no developer run may write, such as a design, is left out of both
unless the item grants it, because neither run will change it: every piece of
one design names that design. Nothing here enforces anything — the promotion lease still serializes
integration, and a change whose target moved is still replayed onto where it went
— and what it buys is the difference between one wait and a replayed, re-checked,
freshly reviewed run, or a stopped one where the replay will not apply. An item is
held for exactly as long as the run it would have raced lasts, because the
conflicts are re-read at every pull from what is actually in flight — and in
flight means a run whose status is pending or running, whatever phase it is in:
a run integrating is in flight and holds its epic until the promotion settles.
That is one predicate, `runstate.Status.InFlight`, and it is the same one the
store's listing of incomplete runs and the running line of `yoyo status` are
built on, so a run the guard holds an item behind is a run that line lists — or,
for a run paused on work its item waits on, the waiting line beneath it: such a
run still holds its epic and its files, because its change is still in its
worktree, and it holds no developer slot. A run waiting because its item is in
none of the epics you named is the exception for files: nothing carries it on
until you add the item or turn epic mode off, so it holds no epic member back
over a file they share, and is brought up to date with the member's change when
it lands
([which epics the factory works on](../epic-mode/which-epics-the-factory-works-on.md)). A run
whose status is succeeded, failed, cancelled, or timed out is a record of its
item and holds neither a developer slot nor the epic, whatever branch or pull
request it left behind and whatever a person has yet to decide about it. And the slot a
hold frees is not idled: the pass carries on down the order to the next item that
races nothing, and both runs record what the sequencing did — the one that waited
says what it waited for, and the one pulled past it says which items it was pulled
ahead of.

The line the pass prints for a held item names the run it was held behind — the
run's identifier, so it can be checked against `yoyo status`, and the item that run
is over — and says what the last pull that held the item found rather than the
first. A watching session renders its report when it ends, which can be days after
a hold was first recorded, and an item held behind three runs in turn over that
time is one line naming the third. It once named the first, in the
present tense, and a report that said a run two days dead was "already in flight"
was read as the guard holding a slot on it.

## Work a conversation carries

Not everything in the backlog is a developer run. Promoting a document the
architect owns, settling a decomposition, recording a decision: those happen in a
conversation with a role, and the harness's own checks already say so — the
artifact homes are default-deny for a developer's diff, so a run pointed at one
of them produces a correctly refused empty change. What it also produces is a
spent run, two review rounds, and two rounds counted against that item's cap, so
an item mis-selected twice reaches its cap having done nothing and escalates work
nobody ever started.

So an item says what carries it, and whose conversation that is. The Lead Product
Manager sets `executor` on the item as it is admitted — `conversation:` followed
by the role, as in `conversation:architect` — and `update` takes it too, for work
already in the queue. The bare word `conversation` is refused: from the handoff
until whoever holds the item starts on it, the role named here is the only thing
that says who has it, and a marker that named none left exactly that stretch
unattributed. An item carrying it keeps its place in the order, is reported in
the queue with what carries it, and is never selected for a developer run. It is
not a wait, and the pass says so rather than counting it among the items that are
about to become pullable: nothing clears, and what moves it is somebody opening
the conversation the item names. Work that says nothing is a developer run, which
is nearly all of it.

Naming the item yourself is unaffected. `yoyo run <id>` is you deciding, and the
marker steers what the harness chooses rather than what you may ask for.

The marker is not retroactive, which is the part worth knowing before you rely
on it: it covers exactly the items that carry it, so work admitted before you
started marking carries none and is chosen as ordinary developer work. Bringing
an existing queue under the guard means marking its conversation-executed items,
one `update` each, in the Lead Product Manager's conversation.

Two things now read the shape of conversation work, so an item left unmarked by
mistake is caught before a run is spent on it rather than by the run. An item — "The architect designs side conversations with
merge-back", done when "the design is recorded in the governed documents" — was
admitted with no executor; nothing refused it, the tracker called it ready, and
a developer run was handed it after its design had already merged.
[The diagnosis](../../history/diagnoses/yoyodyne-ifd-367-conversation-item-dispatched.md)
traces it. So admission refuses a creation or update whose done-means says a
design or a ruling is recorded, published, promoted, or ratified, or whose title
has the architect as its subject, when the item names no executor — with the
marker named as the fix — and the run asks the same question of the item it is
handed, before it claims it, for items that reached the queue some other way.
The reading is narrow on purpose: "decision" is what triage records on an item,
"the design" is cited by nearly every developer item, and neither fires. A
grant under an artifact home turns the reading off, because a grant is
somebody's decision that a run writes there.

A marked item also closes when its work lands, rather than by hand. A
design-only item's landing is a revision in a document the marked role owns,
and until now the only thing that carried that back to the tracker was the
Lead Product Manager closing the item on evidence some turns later — twice, once
after a developer run had been spent. Now every pull reads the documents the
marked role owns, and an item whose identifier opens the reason of a revision
in one of them, made by that role — `<item> - side conversations designed` in a design's revision log — is closed at that pull, with the
document, the revision, and the revision's own words in the close reason. The
convention is that the reason *opens* with the identifier: a revision that
mentions an item further in — "published under <item> after three
reviewer reports" — is about something else and closes nothing. Closing takes
no developer slot, so a pull that starts nothing because every slot is busy, or
because the limit on pull requests waiting for a person is reached, still reads
the queue and closes what has landed; only a held intake or a pause stops it.

The identifier says which item a revision is for, not that it is the revision
the item asked for, so an item whose text names the documents it is to revise
— by path, `docs/designs/artifact-contract.md`, or by file name,
`artifact-contract.md` — closes only once every one of those documents the role
owns has such a revision, and not on the first. An identifier written alone
names its document only where prose would not write it: three or more words
joined by hyphens, such as `portable-agent-configuration`, or a digit among
them, such as `v1-harness-design`. An identifier of one or two words, such as
`dashboard`, `brief` or `follow-ups`, is as often the ordinary word in a
sentence, so written alone it names nothing, and an item that uses it in its
prose does not wait on that document. A revision opening with its
identifier in a document its text does not name is written onto the item's
notes as related, once, and the item stays open; the note says which named
documents still have no revision. Only the item's title, description, design
and acceptance criteria are read for names, never its notes. An item that
names no document the role owns closes on the first such revision, as before,
and its close reason says no named document was checked. A parked item is
never closed this way, whatever has landed: the pull names it, saying what it is
parked for, and it stays open until the Lead Product Manager closes or retires
it, or releases it, when the next pull closes it. A close you
disagree with is one you can read and reopen with a note, and the reopen
holds: the revision the item was closed on is written onto the item, as
`yoyodyne_landed` in its metadata, before the close, and a pull that finds an
open item still carrying that revision leaves it where you put it rather than
closing it again a minute later. What closes it again is a later revision
opening with its identifier, which is a new landing. The development manager's
conversation owns no document, so an item it carries is never read for a
landing; and an item nobody marked is a developer run, whose landing is its
merge.

## Parked work

**Parked work is out of reach until somebody puts it back.** Some admitted work
is work you still want and do not want started: deferred by a scope decision,
waiting on something outside the harness, held back until a design settles. That
is not a priority, and expressing it as one is what this exists to stop. A
priority says what comes before what among the work that is to be done, so the
bottom of the order is the last thing pulled and not the thing that is never
pulled — and `--watch` drains queues as a matter of routine. Once one did: it reached work a scope decision had put off the critical path, started it,
and the run failed having cost $34.38. Nothing about the selection was wrong. The
deferral lived in a convention nothing that selects work could read.

So the Lead Product Manager parks it, with `park`, and the reason is the action's own
reason. A parked item keeps its place in the order, is listed as parked wherever
the queue is shown, says why it is parked when you read it, and is never selected
however far the queue drains. It is not a wait: nothing clears, and what moves it
is `unpark`. Work can also be admitted already parked, with `parked` on the
creation, because the identifier a creation assigns does not come back until the
next turn and the item is pullable in between. Neither works on closed work,
which has left the backlog anyway.

Naming a parked item yourself is unaffected, exactly as with the executor:
`yoyo run <id>` is you deciding, and parking steers what the harness chooses
rather than what you may ask for. Parking is not retroactive either: it covers
exactly the items that carry it, so a queue parked by convention stays selectable
until each is parked in fact, one `park` each.

## Work waiting on a design

**Work waiting on a design is held the way parked work is.** An item labelled
`needs-design` is held from every start the harness chooses — the pull, a
re-run the development manager decided, and the pipeline's own start, which
catches a label applied after a pull chose the item — until a document in
docs/designs naming the item among the items it answers lands on the target
branch and the development manager, for now, removes the label
([the design](../../designs/needs-design-gate.md)). The queue marks it on its line and
says what it waits on, and a pull passes it over as **waiting on the architect's
design**, naming her as the one to move. Labelling an item whose run is already
going holds only new starts: that run carries on as it would have. Naming the
item yourself is not held either, and the run records in why it was started that
your naming overrode the label. Adding the label wakes the architect's
conversation with the item named, whichever path added it, and once a day
she is woken again for every item still carrying it
([the recurring tasks](../configuration/recurring-tasks.md) say how).

Each item waiting on her design is shown among the dashboard's factory problems
and on `yoyo status` as hers: its priority, **waiting on the architect's design
since** a time in local time with the zone, and how long ago that was. P0 items
come first, then the longest waits. The tracker keeps no time for a label being
added, so the time is when a watching session's pull first saw the label, which
is within one pull of its being set while a session is running and later by
however long none was; an item no pull has seen yet is shown saying its time is
not recorded. The pull's refusal says the same time. Taking the label off ends
the wait and the entry, and putting it back starts a new one. A P0 item still
waiting more than a day is reported to the Lead Product Manager once, as the
harness's own report, and stays among the factory problems until the label
comes off.

## Work the repository is not ready for

**An item the tree cannot serve is not dispatched, and the read that says so is
free.** Four items in a fortnight were handed to a developer that could not do
them, and each cost a full run to establish why: one asked for machinery that was
whole and approved on a branch nothing had merged, one for a conversion whose
subject is on a branch too, one was written blocked on a design answer that came
back negating every condition it stated, and one cited a symbol a commit weeks
earlier had deleted. Every one of them was reported by the tracker as ready to
pull, and correctly: the tracker knows about dependency links, and none of those
four was expressed as one.

So before a slot is spent, the pass reads what the item asks of the repository.
Two readings, both cheap, and neither of them a judgement about the work:

- **What the item pinpoints.** A `file:line` or a package-qualified symbol in the
  item's title, description, design guidance, or acceptance criteria is read
  against the tree. A citation naming a file the tree does not have, a line past
  the end of one it does, or a symbol nothing declares is the cheapest possible
  already-satisfied signal. A symbol is declared when a package of that name in
  the tree's Go source declares that function, type, constant, or variable, or
  that method or field on that type, however few places call it. A symbol the tree does not declare is then looked
  up in Go's standard library, read from the release lists under the Go
  installation's `api` directory, because a citation such as `os.Hostname` is
  correct whether or not the tree calls it yet; the refusal for a symbol found
  in neither says whether it was cited as a repository name or as a name in a
  standard package. Go is the only language whose names are read, so a symbol
  holds an item only where it can be told to be Go: its package is one the
  tree's Go source declares, or — in a tree with Go source — one in Go's
  standard library. A qualified name in a project with no Go source, one whose
  package is neither, and a standard name on a machine where Go's standard
  library cannot be found (no Go installed, or a released binary, which is
  built with `-trimpath` and does not know where Go is) are passed through
  rather than held. The pass names them as not checked, and nothing is
  reported as failing on their account. A bare path is deliberately not read as a citation:
  an item that names `docs/guides/configuration/agents.md` is as likely to be asking for
  the file as citing it. Neither are the notes, which are where the harness
  appends each run's record and where an implementation plan names the files the
  work will create.
- **What the item says about itself.** A sentence in which the item states that
  something has to happen first — *blocked until*, *gated on*, *not decomposable
  further until*, *shipping after … and inheriting its machinery* — is sequencing
  that lives where nothing which pulls can read it. The phrasings are a closed
  list, calibrated against this backlog rather than chosen for how they read: over
  the 435 items the tracker held when it was written, the whole check fires on 15
  of them and on 6 of the unfinished ones, and each of those six states a real
  prerequisite. A sentence that is about what comes after the item is not read as one,
  even where one of those phrasings is inside it: one that says the work it
  names comes *later*, *afterwards*, or as a *follow-up*, or that it *waits
  on*, *depends on*, or *will build on* this item — said as "this item", "this
  one", "this piece", "this slice", "this change", or a bare "this" ending the
  clause, since "it" or "this" with another noun usually names the prerequisite
  and is still read as a wait; one naming an item the tracker records
  as waiting on this one, since recording the sentence as a dependency would
  then make the two items wait on each other for ever; and one naming an item
  this one is already recorded as waiting on, which the tracker holds it back
  for already. A link between an item and its parent is not a wait for any of
  these.

An item that fails either reading is passed over with the unmet prerequisite
named, and it is put on the development manager's docket as an *item the tree is
not ready for* — the one docket entry with no run behind it, carrying what the
item asks for, the read that says the tree does not have it, and who releases it.
The two halves clear differently and the refusal says which: a pinpoint clears
itself, so the item is pulled at the first pull after the code lands, while a
sentence never clears on its own — the Lead Product Manager amends the item, or the
development manager records the dependency the sentence names.

**The reading is remade from the item at every pull, and nothing remembers it.**
Each pull reads the title, description, design guidance, and acceptance criteria
as the tracker holds them at that moment — never the notes — so a sentence that
has been removed stops refusing at the next pull, and the item is taken there
like any other. The docket entry follows the same reading: every pull reads again
each item the docket holds as not ready, and takes the entry off, saying why, as
soon as the item asks for nothing the tree lacks, has left the backlog, or asks
for something other than what the entry quotes — in which case the same pull
dockets it again in the words it now carries. The docket also reads those items
again each time it is built for the development manager to read, from the
tracker and the primary checkout as they then stand, so a hold whose sentence
is gone is taken off before she is shown it, even while every developer slot is
busy and no pull is made. Until that existed nothing took an
entry off: one went on quoting "this item does not start before <item>'s design lands" after the Lead Product Manager had removed the words and after the
item had been dispatched and closed.

A sentence is quoted whole, with the field it is in — `its description says
"…", which the readiness check read as the item saying it cannot start until
that has happened` — so whoever reads the hold sees exactly which words it was
read from, and because a copy left in a field nobody looked in outlives an
amendment to the one they did. Where the sentence names another item, the hold
says that the development manager's release is recording that this item waits
on that one. The design guidance and the
acceptance criteria are said to be fields the Lead Product Manager's update does not
rewrite, since it takes the title and the description only and her read of an
item is bounded: a sentence there is one she can be shown the refusal for and
not be able to remove herself.

**The refusal also reaches the Lead Product Manager.** When the entry is docketed, the
same finding is filed as a report — from the harness itself, naming the item and
what it states — into the pile her conversation is given, so amending the item
is put in front of the role that can do it rather than relayed to her by whoever
read the development manager's docket. The docket entry stays, because recording
the dependency the sentence names is still the development manager's. One entry
is one report: a pull that finds the entry already standing says nothing more,
and an entry taken off and then docketed again — the item restated, or the
sentence put back — is reported again.

Naming the item yourself is unaffected here too. `yoyo run <id>` is you deciding,
exactly as it is with parking and the executor.

Two failures are possible and both are reported rather than hidden. A repository
that cannot be read says nothing about any item, so the item is dispatched
exactly as it would have been and the failed reading is printed beside the pass —
turning an unreadable checkout into a stopped line would be a worse failure than
the one this guards against. And where the finding cannot be written to the
docket, the refusal still stands and says so: dispatching an item the tree cannot
serve in order to avoid losing a line of the record would spend a run to save a
sentence.

## Work held behind an item in another factory

An item that may not start before an item in another factory on this machine is
live says so on a line of its own description, never its notes:
`waits-on-factory: shop:shop-12`, the other factory's project id, a colon, and
the item there. The pass asks that factory with its own `yoyo item live --json`,
run with the binary its launch agent names, and starts the item only once the
answer is live. The question is asked beside the pull rather than inside it, at
most once a minute for each item, and given 30 seconds: until an answer comes
back the item waits, and every other item is chosen as before. Anything but
live holds it, and so do a factory that cannot be read, one that does not
answer in time ("shop did not say within 30 seconds whether shop-12 is live"),
and a name with `@` and a machine name, which no build reaches yet. The reason
is shown with the other reasons a pass gives for ready work it did not start,
as waiting on an item in another factory, and it never names the other
factory's paths.

## A step only a person can take

**A step only a person can take holds the work until a person records taking
it, and closing an item never records it.** Some work must not start until somebody has actually done something —
read a soak, signed a release off, checked a migration against production. The
tracker cannot say that. It knows one kind of completion, an item being closed,
and machinery closes items: once the parity soak's done condition
reserved the operator's own reading of that soak, the only encoding available
was an item somebody closes, a run closed it, and the flip that depended on it
became pullable with the operator's step untaken.

So the step is declared on the work it holds, by naming it after `human-gate:`
on a line of its own — in the item's title, description, design guidance, or
acceptance criteria, the fields somebody authored and not the notes the harness
appends each run's record to:

```
human-gate: soak-reviewed — the operator has read a week of soak runs and is content to flip
```

Nothing is inferred: a step invented out of prose would stop work nobody meant
to stop, so the marker is the whole of it. An item carrying a step nobody has recorded taking
keeps its place in the order, is listed as
waiting on a person wherever the queue is shown, is named on the status's
needs-a-human line with what the person has to do, and is never selected however
far the queue drains. It is not a wait: no run passes it, no check passes it, and
neither does closing anything — not the item that declares it, and not the item
it depends on.

The step holds selection — every route by which the harness chooses the work —
and not every route into a run. The pull above refuses it, and so does a re-run
the development manager decides: `yoyo triage rerun` is the harness choosing the
work, which is why the intake hold applies to it, and the same classification
puts it behind the step, refused before the stoppage's one re-run is claimed and
in the same words the queue holds the item with. Naming the item yourself is
unaffected, exactly as with parking and the executor: `yoyo run <id>` is you
deciding, and the step it reserves is yours to take or to waive. Waiving it
that way leaves no record. A step is listed only while its item is admitted, so
it leaves `yoyo gate list` and the needs-a-human line the moment your run claims
the item, and a run that lands closes the item with no act recorded and nothing
saying the step was passed without one. Record the act first if you want the
record to say so.

A declaration nothing could read — a mistyped name, no separator between the name
and the sentence, nothing said about the act — holds the work in exactly the same
way, and the queue and the status both say what is wrong with it. That is
deliberate and it is the same failure in miniature: you wrote a line meaning to
reserve your own step, and a reader that quietly dropped what it could not parse
would turn that into an item with no step declared, pulled past a step nobody was ever
asked to take. Nothing records an act against one of these, because there is no
name to record against; what clears it is correcting the line on the item.
`yoyo gate list` names the item and the problem.

What passes it is
`yoyo gate record <name> --for <item> --by <you> --did "<what you did>"`, and
that is the only thing that does. The record says who took the step and what
they say they did, because a step passed by nobody in particular and described by
nothing is the flag this replaced; a step already recorded is refused rather than
overwritten, so the record keeps saying whose act it was. `yoyo gate list` shows
what is still waiting, on which item, and what has been recorded.

**A name is not spent by being recorded once.** The act is recorded against the
item that declared the step, and passes it there and nowhere else. That is what
makes the useful names usable: `release-signed` is a step taken once per release
and `soak-reviewed` once per soak, not once ever. Declare either on the next
piece of work and it holds that work until somebody signs that one off, whatever
was recorded before — which is why `--for` is required and not a nicety. If the
name alone decided it, the first act would pass every later declaration of the
word, the next release would be pullable on the strength of the last one's
signature, and you could not even record the new act, because the step would
already read as passed. That is this mechanism's own failure arriving through
the namespace rather than through the tracker.

A workflow definition declares one the same way, as `gate:` on a state, and the
executor performs nothing at that state until the act is on the record — the
instance stands exactly where it was, and steps on when it is next stepped after
somebody records it. A step whose record cannot be read is never treated as taken.
There the act is recorded against the instance rather than a work item, and for
a sharper version of the same reason: every instance of one definition reaches
that same state, so an act against the name alone would approve one run's step
and every run the harness made afterwards.
That half is less visible than this one, and it holds less than this one does
today. An instance held at a state waiting on a person says so in the refusal raised when
something tries to step it, and no status surface lists it. And a step declared on a state
holds what the executor performs — nothing more. Under the delivery trial the
definition observes the run rather than performing it, so a `gate:` written on a
delivery state in a project's own copy does not hold the run: the pipeline
delivers as it always has, the observing instance stops being stepped at the
state waiting on a person, and the run records a `workflow_divergence` saying so. That is this
mechanism's own failure by another encoding, and it stays so until the executor
is what delivers. Nothing shipped declares a step on a state today, so there is
no such instance to miss; a definition that declares the first one wants that
surface, and the executor performing, with it.

## Why each item was chosen

A fifteenth thing deliberately keeps nothing out: an item whose goal was amended
after it was admitted is pulled exactly as it would have been, because
[staleness reports rather than decides](../documents/goals-and-staleness.md#what-a-change-upstream-leaves-stale),
and what changed goes into the run's recorded reason instead.

Two things make this accountable rather than work happening behind your back.
Holding intake stops it choosing anything more while what is running finishes,
and is read at every pull rather than once at the start, so a hold you place
mid-pass takes effect at the next selection. And every run it starts records in
durable state why that item was chosen — its place in the order, how much of the
queue was pullable, how much of the machine was free, anything upstream that had
moved, and whether conflict-avoidance shaped the choice. `yoyo status` reads it
back.

The configuration is re-read before every pull for the same reason: a capacity
you raise or a priority you reorder mid-pass is picked up the next time it
chooses, rather than at the next restart. Runs already in flight keep the
configuration they started under.
[The scheduling guide](../configuration/scheduling.md#scheduling-ready-work) has the rest.
