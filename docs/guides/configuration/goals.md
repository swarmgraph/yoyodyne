---
id: goals
kind: guide
title: Configuring admission, attribution, and staleness
covers:
    - internal/config
    - internal/admission
    - internal/goal
    - internal/artifact
    - internal/staleness
    - internal/conformance
    - internal/workflow
    - internal/invariant
checked_at: 5f5f02590be855bda561ccbd92000fea65b3cc61
built: built
parent: configuration
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-07T12:00:00Z
    reason: Moved from docs/configuration/goals.md into the guides folder (configuration move, the goals guide, yoyodyne-fxc0.9). The text is moved, with an opening paragraph added, links corrected for the new folder, and each use of a retired word reworded in plain words. The sections it holds were deleted from docs/configuration.md in the same change.
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-08T02:59:17.507151Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5550, for document-5550.1 under the automatic approval policy
---
# Configuring admission, attribution, and staleness

Part of: overview > configuration

This guide is for an operator setting up or changing, in
`.yoyodyne/config.yaml` and the product's documents, how work comes to be done
and what it is held to. It answers what reaches the work queue and on whose
approval, how work is traced back to the brief, how a goal claims the work
attributed to it, what a change upstream leaves stale, how a release is judged
ready, and the invariants a change is held to.

[The configuration index](../../configuration.md) lists the other configuration guides.

## What reaches the queue

**`approvals.work_items` decides whether you are asked about every work item.**
It is `human` until you say otherwise: every item is put to you before it is
admitted to the queue. Set it to `automatic` to move that approval up to your
goals, which is what it exists for — work that traces to a goal you approved is
then admitted without a further prompt, and you are told afterwards what went in.

**It is opted in to rather than inherited**, for the reason `integration` and
`publishing` are: this is the setting that lets work reach the queue with no
person in the loop, and autonomy is something you turn on once you have the
checks and reviews to justify it rather than something a repository acquires by
extending a bundle or by upgrading the executable. The bundle states `human` at the same value the
harness default holds, so `automatic` never arrives on its own.

**Upgrading does move one thing, and it moves toward asking you.** Before this
key existed the Lead Product Manager could admit work to the backlog directly, and you
were told afterwards rather than asked; `human` refuses that direct admission, so
a project that upgrades and leaves the key alone has a Lead Product Manager that
proposes work instead of admitting it. That is the whole of the change, it is in
the direction of more consent rather than less, and the work is not lost — the
proposal is put to you, and approving it creates the item. Set `work_items` to
`automatic` to have it admit directly again, against goals you approved.

**Approval moved up a level; it did not disappear.** Three things still stop and
ask, and they are exactly what the Lead Product Manager escalates rather than
proposes: work it can attach to no goal, work it says would cut against one, and
work that fits the goals and that it judges to be against what the product is
for. A change to what the goals admit is yours to decide and reaches the queue
through nothing at all: the Lead Product Manager drafts it, and it reaches the
repository only as a [typed write you
approve](../documents/writing-a-document.md). A rewording that
leaves them admitting and refusing the same work is the Lead Product Manager's
to record, and your approval stands through it — see [approving a
document](artifacts.md#approving-a-document).

**Nothing is admitted without asking until a goal is actually approved.** The
attribution has to resolve to a goal an active document states, and that
document has to be approved as it now stands. A goals document nobody approved,
one amended since you approved it — a rewording the Lead Product Manager recorded
as consistent with intent is not an amendment for this — and a repository with no
goals to check against all put the work to you instead, with the reason on the proposal. So
turning it on gets you a second ramp for free: a project that has opted in still
asks about everything until its first `yoyo artifact approve`. It is also why
`work_items: automatic` requires `approvals.goals` to be `human`: admitting work
rests on the goal it serves having been approved, and a project approving no
goals has nothing for it to rest on, so the combination is refused rather than
left to be discovered as a queue that never fills. That refusal only ever names a
key you wrote, because `automatic` is never inherited.

**Both ways work reaches the queue are governed by it.** The Lead Product Manager can
admit work to the backlog directly as well as propose it, and `human` refuses the
direct admission with a pointer at the proposal it should have made instead — a
setting that governed proposals while work arrived through the other door would
say one thing and do another. Decomposition is not admission: a role that may
only create underneath work you already admitted is building structure under a
decision that was made, and it is unaffected by either setting.

**One admission is the harness's own and is governed by neither value: the
item a red landing files.** When the [landing checks](where-checks-run.md#where-the-whole-suite-runs)
fail over a commit that passed every check and review before it landed, the harness files a bug for it
directly, at priority 0, under either `work_items` setting — the operator's
standing order that a red landing files its own item. No role
asks for it and no proposal is put to you: it is the harness reporting that
the target branch is broken, in the one form that stops the next run being cut
from it unnoticed. Its notes record that basis — filed by the harness for the
red landing of the named item and run, on the operator's standing order — and
carry the `Goal served:` line of the item whose landing went red, so the
attribution check reads it as work serving that goal rather than as work nobody
attributed. Nothing else the harness does admits work on its own account.

**`approvals.work_item_exemptions` narrows the question about each item without lifting it.**
It is a list of classes of work this project admits without asking, whatever
`work_items` says, and it is empty until you write one:

```yaml
approvals:
  work_items: human
  work_item_exemptions:
    - diagnosis
```

There is one class. `diagnosis` is work that only looks: it reads what is already
there, says up front what it will read and stops there, and produces findings
rather than a change. It exists because "ask me about every work item" turns out
to be coarser than most operators who set it mean — being asked before something
reads the repository and writes down what it found is not what being asked was
meant for, and with no way to say so the policy stays a sentence nothing enforces.

**The class is the agent's claim about its own work, and the exemption is yours.**
A proposal or a `create` may carry `class: diagnosis`, and it means nothing at all
in a project that has not exempted that class — the Lead Product Manager is told about
a class only where you have exempted it, precisely so it is never invited to claim
one that would change nothing. What keeps the claim honest is that the exempted
class is work that changes nothing: an item claiming to be diagnosis and then
doing something else is an item whose description says what it does, under a goal
that had to resolve, in a queue you read.

**An exemption moves who is asked and never whether the work is for anything.**
Work admitted under one names a goal that *resolves* — one an active goals
document actually states — and nothing weaker. Anything short of that is put to
you exactly as it would be for work claiming no class: a goal the documents do
not state is `unresolved` and refused, and a goal nothing could check against is
`uncheckable` and asked about, because an attribution nobody could check is not
one you agreed to. What an exemption does not require is that the goal be
*approved*, which is what makes it usable by the projects that still ask a
person about each item. The [attribution table](#goals-and-the-work-attributed-to-them) is the same
table for exempted work as for everything else.

**What it narrows is the question about each item and only that.** Under `work_items:
human` the exemption stands the per-item question down, and the goal has only to
resolve. Under `work_items: automatic` there is no per-item question left to
narrow: the approved goal is the whole of what admits work there, so an exempt
class is admitted on exactly what admits every other item, and a goal nobody
approved — or one amended since — puts the work to you as it would anything
else. An exemption that reached past the per-item question would be a carve-out
admitting work under a goal nobody approved, which is the opposite of the
narrowing it is.

**What was admitted without asking is reported where a decision would have been.**
Each item is named with the goal it traces to and with what actually admitted it
— the approved goal, or the class you exempted — in the conversation and in
`yoyo chat --message ... --json` under `admitted`, where they are the `goal` and
`basis` fields. The two are not the same answer: under an exemption the item
still names a goal, and the goal is not what let it through. The item's own notes
record the same basis, and never that you approved the item. The conversation's
event log records an admission as its own event, so work nobody was asked about
is never readable as work somebody approved.

**Approving writes nothing but the approval.** The prose, the title, what the
document supports, and its status are untouched, so an approval can never become
a way to edit a document by another name — the document itself stays the owning
role's to change. Approval is recorded as yours rather than as a role's, because
every one of these documents is drafted by the role that owns it, and an
approval a role could record would be that role approving its own document.
Refused, rather than recorded: an approval with no reason saying how you gave it,
a second approval of a revision already approved, and approving a document that
has been superseded or retired.

## Traceability: references and orphans

Identity makes a relationship expressible; it does not make it true. So the
chain is validated across the whole set every time the artifacts are loaded, and
what it finds is **reported, never refused** — the opposite of how a document
with no usable identity is handled, and for the same reason a malformed
specification is still read. A broken relationship is a thing to correct, not a
reason to lose a document somebody wrote. What each document's revision log says
about who changed it is reported in the same place and for the same reason, so
one listing says everything that is wrong with the documents that loaded.

| Reported as | What it is |
| --- | --- |
| `dangling-reference` | A `supports` entry naming an id no artifact answers to. Both ends are named: the file the reference is written in, and the id it names. If that id belongs to a file that is in an artifact home and was refused, the report says so and names it, rather than reading as a document nobody wrote. |
| `orphan` | An artifact that nothing connects back to the brief. Following `supports` upstream from it — through as many artifacts as the chain runs — arrives at no `brief`. |
| `unauthorized-revision` | A revision recorded under a role that does not [own the document](artifacts.md#who-may-change-an-artifact). Reported once per document, naming which entries crossed, because opening the file and deciding is one job however many there are. |

Two kinds are never orphans. The **brief** is the root, so nothing is upstream
of it. A **decision** record says how the product is built rather than what it
is for: it is taken in service of the goals without being a statement of intent
downstream of them. Everything else — goals, non-goals, designs, and
specifications — has to trace to the brief.

Only references that resolve are followed, so a reference that names nothing is
reported once as the broken name it is rather than guessed at. Nothing is
followed twice, so two artifacts that support each other are reported as
reaching nothing rather than sending the check round in a circle. A repository
with no `brief` recorded at all is told that, once per document, instead of
being told that each of its documents is separately unconnected.

An artifact that is `superseded` or `retired` still answers to its id and still
holds its place in the chain. The record of what was intended is what makes a
later change traceable, so a design that traces through a goal since replaced is
not an orphan.

```sh
yoyo artifact list   # broken relationships go to stderr beside the listing
yoyo artifact show v1-goals   # and what is wrong with one document, for that one
yoyo artifact check   # the same reading with an exit code, for after you edit one
```

`--kind` narrows the listing and not the reporting: the chain runs between
kinds, and a listing narrowed to the goals would otherwise hide the design that
names one of them and resolves to nothing.

`check` is the one of the three that refuses. It reads every governed document —
the artifacts, the goals stated in them, the invariants, the index at the door of
each home, the Markdown links written in any file a developer's change may
not touch, and the document tree under the overview — and exits 1 on a defect
in any of them, naming the file, the role that owns it, and the command that
reaches that role. The document tree's rules fail only once every document
names a parent, and the check says how many are still to place until then; an
edited file in the history folder fails from the start. A parent missing its
link down to a child, a `Part of` line that does not match, and two part
descriptions covering one code file are listed and never fail
([the document tree check](../documents/keeping-documents-true.md#the-document-tree-check)). It exists because these
documents live in directories every developer's diff refuses, so a defect in one
is nobody's to fix but the owner's: the checks that read them during a run
escalate what they find instead of failing, and this is where it fails. Run it
after you edit one of these documents; apart from the case below, nothing else
you run will go red on what you wrote. A broken link written anywhere else is a
developer's, and it fails in the check that found it rather than here. A link in
one of these documents that names a file or folder the change in hand moved or
deleted, one there at the commit the change starts from, fails `make test` as
well as this command, because that change is the one to stop: it puts the file
back, and the move lands once the document's owner has pointed the link at the
new place. A link to a file an earlier change moved, or whose fragment names a
heading its file does not carry, is only reported to the owner, like every
other defect in these documents.

## Goals, and the work attributed to them

The chain's last link runs from a work item to a goal, and a work item is in the
tracker rather than in an artifact home. So the goals themselves are read out of
the goals artifacts: **every entry under a goals document's `Goals` heading is a
goal work can be attributed to**, and an attribution resolves by naming that
goal's stable identity.

**A goal's identity is written in square brackets at the start of its entry** —
`- [traceable-chain] Maintain a traceable chain ...` — and is lower-case
letters, digits, and single hyphens between them. It is assigned once, never
reused, and unchanged by every re-wording of the sentence beside it. The words
are what a reader reads and what a work item displays; they are not what the
match depends on, so amending a goal orphans no item attributed by identity and
refuses no admission that names the identity. Brackets holding anything else —
a phrase with spaces, a path, a Markdown link — are prose, and an entry carrying
them states no identity rather than a malformed one.

**A goal that states no identity is matched on its words**, with case,
surrounding and repeated whitespace, and trailing sentence punctuation folded.
That is the older arrangement, it still resolves, and it is the one a re-wording
breaks. So is an admission that quotes a goal's earlier wording and names no
identity: the words are the whole of what it gave, and they match nothing.
`yoyo goals list` says which goals carry no identity, `yoyo goals attribution`
says which work items still match that way, and `yoyo goals reattribute` moves
those items onto the identity where the goal has one.

**How long a goal's words may be depends on whether it carries an identity.** A
goal with an identity is named by that identity, so it is read whatever the
length of its words, and work names it by the identity alone or with the words
beside it. A goal with no identity can only be named by its words, and the
fields a goal is named in hold 400 bytes, so one longer than that is not read:
`yoyo goals list` and `yoyo goals check` report it as a goal work cannot name.
Writing a goals document through the harness that states such a goal is refused
when it is written, naming the goal and saying why, before anybody is asked to
approve it; give the goal an identity or shorten it.

**An identity two active goals carry picks out neither.** It is reported by
`yoyo goals list` on stderr, carried into `yoyo release`'s goals check, and work
naming it is refused until one of the documents is corrected — choosing between
them would be exactly the guess identity exists to remove.

Only a `goals` artifact is read this way. A brief or a design with a `Goals`
heading of its own states no goals work may be attributed to — the goals are the
Lead Product Manager's document, and reading intent out of anything with the right
heading is how a design comes to authorize its own work.

The `Goals` heading is the heading whose **whole text** is `Goals`, at any
level. A title that merely opens with the word — `# Goals for V1` — is a title,
and a document with no such heading states no goals and is reported as stating
none. Writing such a goals document through the harness, or one whose `Goals`
section has no goal under it, is refused when it is written, before anybody is
asked to approve it. A goals document that was retired or superseded is not
reported for stating none, because nothing can be attributed to it either way
and nobody revises it again. The exactness is load-bearing rather than pedantic: a title read as the
section opens the goals at the document's top level, and nothing written below
it can then end them by level, so everything in the file becomes something work
may be admitted under.

Each goal is one top-level list entry under that heading, and its statement is
**that entry's opening paragraph, rejoined onto one line**. Markdown is normally
hard-wrapped, so a goal written across several lines is the ordinary case: the
lines that continue it are joined with a single space, and the goal is recorded
whole rather than as its first line. The statement ends at the first thing that
is not more of the same sentence — a blank line, an unindented line, a nested
list entry, or the emphasized `*Supports: ...*` trailer naming what the goal
serves upstream. A trailer is recognised by the emphasis it **opens** with
rather than by where that emphasis closes, so a trailer hard-wrapped across
lines ends the statement exactly as a one-line trailer does; a line that opens
with an emphasized phrase and then carries on in plain text is the rest of a
wrapped sentence, and continues the statement. Everything after the statement
ends describes the goal rather than being part of it or being another, and a
heading below the
`Goals` heading divides the goals rather than ending them. The section ends at
the next heading at the same level or above, **or at any heading stating what
the product will not do** — a `Non-goals` heading ends it wherever it is
written, including nested inside it, so a document that files its non-goals
under its goals rather than beside them is read as ending the goals there rather
than as stating more of them. Attributing work to a non-goal is worse than
attributing it to nothing, so that bound does not depend on how the document was
nested.

**A wrapped goal is recorded whole and reported anyway.** Rejoining is what
closed the silent truncation that recorded only a goal's first line, so nothing
is refused over a wrap and work naming the whole statement still resolves. What
`yoyo goals list` says on stderr about one is that the rejoining is a reading of
the file rather than something the file states: the words an attribution has to
match exist only once the wrap is put back together, and an indent, or a wrapped
line that reads as the `Supports:` trailer, changes the recorded goal without
changing a word of it. A goal written on one physical line cannot be changed that
way, which is why the convention is worth holding rather than merely tolerating
the wrap. Only a goal in a document that still applies is reported, for the same
reason a broken link upstream is only reported for one: a goal in a superseded
document is not one work can name.

| Reported as | What it is | What it means for the work |
| --- | --- | --- |
| `attributed` | Names a goal an active goals artifact states. | The chain holds. |
| `unresolved` | Names something no active goals artifact states. | A claim that is wrong. Admission is refused, and an item already carrying one is reported for correction. |
| `unattributed` | Names no goal at all, and the tracker witnesses none was ever written. | Work admitted before this check existed. Grandfathered: reported, never refused, and nothing stops it running. |
| `lost` | Names no goal, on an item the tracker witnesses one was written onto. | A record that was destroyed rather than never made. Reported and failed. Where the witness kept the words, they are quoted and putting them back is a restoration rather than a fresh judgement; where it kept only that a goal was written, the words have to be recovered from outside the tracker. |
| `uncheckable` | The repository records no active goal, or the goals could not be read. | Nothing was checked, and it is said so rather than reported either way. Admitting work without asking is refused here, because an attribution nobody could check is not one the operator agreed to; the work is proposed instead and they decide, which is how a repository with no goals yet files the work of writing them. |

An identity that no active goal carries is `unresolved` and says so about the
identity, rather than falling back to the wording beside it: an item names one
goal, and reading its words as a second opinion would be the prose key coming
back in through the failure path. Where the match is on wording, nothing beyond
the folding above is guessed at — a paraphrase is `unresolved` with the goals
documents named, because deciding it was near enough is the inference a resolved
attribution exists to replace.

An attribution is written on the item as a `Goal served:` line — by the creation
that admitted the work, or by an `attribute` action afterwards, appended to what
the item already records rather than replacing it. The newest such line is the
item's current claim, so the goal an item was admitted under is never rewritten
and the record of how it came to be attributed survives. The line names the
goal's identity where the goal has one, and carries the words the document
states beside it for reading:
`Goal served: [traceable-chain] Maintain a traceable chain ...`. What the
harness never does is invent an identity: a goal that carries none is written
down in the words it was named by.

Every write that puts a goal into an item's notes also records that goal in the
tracker's own metadata for the item, under `yoyodyne_goal_recorded`. It exists
because the notes are what gets destroyed: `yoyo` only ever appends to them, but
anything else with the tracker's command line can replace them wholesale, and it
has. Six items lost the goal they were created under that way and read
afterwards exactly like work admitted before the check existed, which is the one
state nothing fails on. The witness is outside the reach of the write that does
the damage, so it survives to say both that an attribution was destroyed and
which one.

The notes stay the record. What an item serves is resolved from them and only
from them, and the copy in the metadata is never read as an answer — an
attribution the notes lost and the metadata answered for would report as intact
while the item stayed empty, which is the same silence arrived at from the other
side. The copy says what to put back, and putting it back is a `Goal served:`
line written onto the item like any other. A goal whose recorded line runs over
400 bytes is witnessed by its identity alone where it has one, which is all
putting it back needs, and otherwise without its words rather than stored cut
in half.

**The witness covers a goal only from the moment it is written.** An attribution
made before this existed carries none, so replacing its notes reads as work
nobody ever attributed and does not fail the audit. `yoyo goals witness` closes
that gap: it records, on every work item whose notes state a goal and which
carries no witness, the goal those notes already state. It writes no attribution
and decides nothing — the statement is the item's own, copied to where a careless
writer cannot reach it — and it is worth running once after upgrading, and again
after any bulk import of work attributed elsewhere. It sweeps every status the
tracker holds rather than the queue, because the command that destroys an
attribution reaches a claimed or closed item just as easily, and most of the
losses on record were on items that had already closed.

**The audit reads as far as the sweep does.** `attribution` walks every status
the tracker holds — `open`, `in_progress`, `blocked`, and `closed` — so a
witnessed loss is a `lost` state it reports and exits non-zero for wherever the
item sits. It once read the backlog alone, and what that cost
is the reason it does not now: nine of the twelve recorded losses were on closed
items, so the slice the audit could not see is the slice the losses were actually
in, and two diagnoses of the same destruction were made wrong against a report
that said nothing about them. `--scope=queue` reads `open` and `blocked` alone
for the narrower question, and either way the report opens with the statuses it
read and the ones it did not.

**`yoyo goals reattribute` moves an attribution off the wording.** An
attribution recorded before goals carried identities names the words, and the
words are what the next amendment changes. It resolves what each item recorded
against the goals as they now stand and appends the same goal named by its
identity, deciding nothing about what any work is for. An item whose recorded
goal resolves to nothing, or whose goal carries no identity yet, is reported and
left exactly as it was rather than guessed at — the first is a claim somebody has
to correct and the second is a document somebody has to amend — and the command
exits non-zero while any item is left behind. `--dry-run` reports the same thing
and writes nothing, which is worth reading before a run over a live backlog. Like
the sweep it walks every status the tracker holds. With `--from-export` the dry run, and `yoyo goals attribution`
too, read the work items from the tracker's export, `.beads/issues.jsonl`,
instead of the tracker: that is for a developer run, which cannot open the
tracker, and it reads what was true when the run's worktree was made. The
migration itself refuses `--from-export`, because nothing appended to a copy of
the tracker is read.

**`yoyo goals origins` backfills where older work came from.** Every admission
now records who asked for the work, and on whose behalf, as fields on the item in
the same write as the admission: the operator, a role's report (with the report
and the role that filed it), a role's own recurring pass, or the harness itself,
and the directive the work answers where there is one. An item admitted before
that reads as origin unknown. This sets those fields on such an item from what its
own notes already state — the role that admitted it, and the report or directive
it was admitted from — and from nothing else. The notes never said whether the
operator or a sweep asked, so an item citing neither a report nor a directive is
left unknown rather than guessed at, as is one whose notes name more than one of
anything; an item that already records an origin is never rewritten. `--dry-run`
reports what would be set and writes nothing.

`yoyo goals guard` is the same loss stopped rather than reported. Wired as a
`PreToolUse` hook on `Bash`, it reads the command an agent session is about to
run and refuses every recognized `bd update <id> --notes` replacement, even
one carrying a `Goal served:` line. An item's notes are append-only: preserve
every earlier note and add a correction with `--append-notes`. It decides from
the command line alone and never reads the item or opens the tracker. In a
developer run it also reads the run's own record, and refuses one command, once,
to tell the developer of [a command the harness
stopped](../checks-and-review-limits.md#how-many-processes-one-run-may-hold). It
also refuses `bd update <id> --status=...` with no `--append-notes` on the same
command: a status set with no note saying what moved it is the other silent
rewrite, the one that once reopened two items in a single day closed on confirmed merges
and released two escalations with nothing on any of them saying so. The
direction of a move is not readable from the line, so a note is asked for on
every status set there; `--claim` is not a status set and passes. The
harness gives it to every developer run it makes on the Claude Code backend,
which is the backend that passes the hook; any other agent session is covered
only by wiring the same command into that session's own hooks. It is passed to
the provider rather than enforced by the harness, so where the hook does not fire
the command runs as it did before and nothing reports that it did.

```sh
yoyo goals list          # the goals work may be attributed to, their identities, and where each is stated
yoyo goals attribution   # what each work item the tracker holds says it is for
yoyo goals witness       # witness the goals already recorded on work items
yoyo goals reattribute   # move an attribution off the wording and onto the goal's identity
yoyo goals origins       # record who asked for work admitted before admissions recorded it, from its notes
yoyo goals guard         # refuse wholesale notes replacement or a status set with no note
```

`attribution` exits non-zero for an item whose attribution is `unresolved` or
`lost`, and zero for one with none. That asymmetry is the decision, not an
oversight: an item admitted before goals were checked is somebody's to attribute,
and a rule that failed every one of them would stop a backlog to close a gap that
has cost nothing yet. An item that lost the goal it recorded fails for the
opposite reason — it passed the check, and what is wrong is that the record of it
was written over. Attributing one is a judgement about what the work is for, so it
is the Lead Product Manager's to make in conversation and there is no command here that
makes it.

Work that has closed is held to one half of that rule. `lost` fails there like
anywhere else, because the record was destroyed and the witness holds the words
to put back. `unresolved` is counted and named on closed work and does not fail:
the item named what the goals stated when it was admitted, the work is finished,
and the ordinary way it stops resolving is a goal reworded afterwards — which is
what `yoyo stale` reports rather than a claim anybody can now correct. Both halves
are printed in the report, so neither is a rule to be inferred from an exit code.

That leaves a pass still owed. When the check arrived, Yoyodyne's own backlog
carried one attribution across seventeen open items, and **the rest are still to
be attributed**: until they are, `yoyo goals attribution` reports most of the
queue as naming no goal, and that is the queue's real state rather than a
reporting artefact. Grandfathering is what keeps the work running while the pass
is outstanding; it is not a substitute for making it. The pass is made by the
Lead Product Manager in conversation, working from `yoyo goals attribution` and using
the `attribute` action on each item — which appends, so nothing already recorded
is lost.

### The agreed passages an item serves

A work item can also name the agreed passages of the product's documents it
carries out, such as one rule or one decision, so a passage can be followed to
its work and back. The Lead Product Manager and the development manager name
them, in `passages` when they create the item or with the `serves` action
afterwards, at most ten at a time, each by its document and by
[the identity in that document's header](artifacts.md). No other role may. The
harness adds one line for each to the item's notes:
`Serves passage: v1-goals p12.3 at revision 7`, where the revision is the one the
document stood at on the target branch then. Naming the same passage again at
the same revision adds nothing; at a later revision it adds a line, and the
newest line for a passage is the one that counts. An item is read as serving the
ten passages named most recently.

The same two roles end a link with `serves` too, by naming the passage in
`ended`, at most ten at a time, with the reason. They do so when the work goes on
and the document no longer has the passage, or its words have changed so that the
work no longer carries them out. One action is refused where one passage is in
both lists. The harness adds
`No longer serves passage: v1-goals p12.3` to the notes and changes nothing
earlier in them. The newest line of either kind decides, so a passage ended by
mistake is named again in `passages`. An ended passage takes none of the ten
places, so an older passage that was past the ten counts again.

An ending is checked against what the item says it serves, and not against the
document. A passage the item does not serve now is refused, naming the item and
the passage; one the document no longer has can be ended, and so can one with a
question waiting on you.

A passage in `passages` is refused where the target branch does not hold the document or the
passage. It is also refused while a change to it asks you a question you have not
answered: the refusal quotes the question, and the work can be linked once you
have answered. Naming a goal is never refused for that reason, so work that names
only its goal is not held up.

The document's writer names the same work from the other side, in
[what became of each edit](../documents/writing-a-document.md). A revision that
names an item serving other passages of the document, and not the edited one, goes
back to its writer. An item that names no passage of the document is accepted, and
a passage it no longer serves is not one it names.

### The documents an item builds

A work item can also say which documents it builds: the designs, specifications,
decisions, part descriptions and guides whose wanted work its change makes true.
The role creating the item says so in `builds`, at most three documents by their
identifiers, and the harness adds a line for each to the item's notes, once it has
found the document on the target branch:
`Builds document: lending-tools at revision 4`. An empty list, `"builds":[]`,
says the item builds none, and adds `Builds no document`.

An item that only mentions a document does not build it, and only its writer
knows which it is. So where the title or description in a `create` names a
document marked proposed or partly built and the action gives no `builds`, the
creation is refused back. The refusal names the document and gives both answers
as they are to be written. A document is named by its path, by its file name, or
by an identifier of three or more words, or of two or more with a digit in it;
an identifier such as `dashboard`, written alone, is taken as the ordinary word.

The Lead Product Manager, the development manager and a program manager creating
an item in its own lane may all give `builds`. The first two can also say it of an
item already admitted, open or closed, with `serves`, and end a link by naming the
document in `builds_ended`, which adds `No longer builds document: lending-tools`.
A `serves` gives at least one of `passages`, `ended`, `builds`, `builds_ended` and
[`epic`](#whether-an-item-counts-as-an-epic). The newest line for a document decides. An empty `builds` is
refused on an item that says it builds a document, because that link is ended by
name. Any other text a role gives in a conversation for an item's notes, such as a
note, a reason, or a document that answers the item, is refused where it holds one
of these lines.

Some items are never asked: one made from a proposal, one the harness filed or a
person created by hand, one whose description was changed afterwards, and one whose
document was built then and is partly built now. `yoyo document builds` lists each
that names a document marked proposed or partly built and has none of the three
lines, at most 20 at a time with how many are left: unfinished items first, those
of open epics before the rest, then closed ones. An item that closed before
15:00 PST on December 30, 2026, when this began, is not listed. The Lead Product
Manager's recurring pass is handed the same list and settles each item with
`serves`; nothing on it waits on you, and nothing is held back by it.

### Whether an item counts as an epic

[A document's page](../reading-a-document-page.md#the-labels-under-the-title)
shows the epic its work is under, one you have not named included. The tracker does
not tell an epic, which is work with one outcome and finished when its pieces are,
from a general heading that only collects work of one kind. So the item says it.
The Lead Product Manager or the development manager gives `"epic":true` or
`"epic":false` on a `create` or a `serves`, and the harness adds `Counts as an
epic` or `Does not count as an epic` to the item's notes. The newest line decides,
and other text a role supplies that holds either is refused. A program manager's
creation that gives `epic` is refused.

An unfinished item carried in a role's conversation, with a document's work
anywhere under it, that you never named as an epic and that has neither line is on
the list `yoyo document builds` prints, until one answer takes it off. The answer
changes nothing about what may start, or about the epics you name.

## What a change upstream leaves stale

A goal can be amended while the designs that serve it and the work admitted
under its old wording carry on unchanged. The amendment is somebody exercising
authority over their own document; the silence after it is the problem, and
`yoyo stale` ends it.

```sh
yoyo stale          # what a change upstream left unanswered downstream
yoyo stale --json   # machine-readable
```

| Reported as | What it is |
| --- | --- |
| a document | An artifact something upstream of it — through `supports`, as far as the chain runs — changed after the artifact itself was last revised. |
| open work | An admitted item whose goals document, or anything upstream of it, changed after the item was admitted. |
| a contradiction | Two active documents of the product's intent that say opposite things, both named: two active briefs; one statement one document states as a goal and another rules out as a non-goal, matched by the goal's identity where both carry one and otherwise by the words; or one goal identity two documents give to different goals. |

A contradiction is reported only where the documents' own structure makes it
readable — whether two paragraphs mean opposite things is a reading for a person
or the owning role, and a guess at it would be a report nobody could trust. Like
the rest, it refuses nothing and `yoyo stale` still exits zero: which document is
right is the owner's decision. `yoyo conformance` carries each one as a note on
its staleness survey.

A change is an `amended`, `superseded`, or `retired` revision. A `created` one is
not: a document that did not exist cannot be what anybody was working from. Each
report names the document that changed, when, the role whose authority it
happened under, and the reason it recorded — a rewording and a reversal of
intent are the same event without the reason.

Two things are never reported. An artifact that is itself `superseded` or
`retired` stated what was intended and stopped, so it is not asked to answer for
what happened upstream afterwards. An item naming no goal, or one the goals do
not state, has no reference to follow at all; that is a gap in the chain, and it
is [reported where attributions are](#goals-and-the-work-attributed-to-them)
rather than restated here. The counts say how many admitted items were judged
and how many were not, so what this could not answer for is never silence.

**Nothing is stored.** Staleness is a comparison over records that already
exist — each artifact's header, and the tracker's record of when an item
was admitted — rather than a mark somebody writes. A header in the short form
keeps its latest amendment on its `amended` or `changed` line, and when the
document last said something on its `changed` line, so it is reported exactly
as a header listing every revision was. Where an upstream document changed more
than once since, the report gives the latest change with its reason, says how
many revisions the document has had, and names `git log -p` on its file as where
the earlier ones are. So a document edited by hand
counts exactly as one amended through the harness, a process that dies between
the amendment and anything else leaves nothing unmarked, and there is no second
account of staleness that can disagree with the documents. What it costs is
where it clears: an artifact stops being reported once its owner records a
revision later than the change that says something, which is the durable record
that somebody looked at it. A revision that only gives a goals document's goals
their identifiers, or only places the document in the document tree with its
text unchanged, does not clear it. A work item carries only its admission time, so a stale item stays
reported until it is closed. The tracker's own modification time is deliberately
not used for this — it moves when the harness records what a run cost, and
staleness that vanished because a price was written would be a signal nobody
could trust.

**Stale is not cancelled.** Nothing is stopped, closed, blocked, or reordered,
and the command exits zero whatever it finds. A change to a goal's wording is
frequently not a change to what the work should do, and failing a build over an
edit would teach an operator not to edit. What happens to stale work is the
operator's decision or the owning role's; this surfaces the condition.

A tracker that cannot be read costs the work half of the report rather than all
of it: the documents still report, and the report says the queue was not read
instead of rendering it as one nothing has moved under.
## The release-readiness workflow

Every check above answers for one thing, and `yoyo conformance` asks the whole
set together — which is what [cutting a
release](../developing-yoyo/cutting-a-release.md#cutting-a-release) waits on.

```sh
yoyo conformance          # what a release is tagged behind
yoyo conformance --json   # machine-readable
yoyo conformance --notes  # the Markdown section a release's notes carry
yoyo conformance --notes --from-export  # the same, read from the tracker's export, inside a developer run
```

The order the checks run in is not code. It is a **workflow definition**: a
state machine in YAML that selects actions the harness registered in Go, maps
each outcome to where the sequence goes next, and ends in one of two terminals —
`ready`, which lets a tag be cut, and `mismatch`, which refuses it. This build
ships one, and a project that wants its own writes it here:

```
.yoyodyne/workflows/release-readiness.yaml
```

Nothing is merged between the two. A project that writes one owns the whole
sequence from then on, which is the only arrangement where reading the file
tells you what actually ran; `yoyo conformance` names which of the two it read,
and the content digest it pinned, in everything it prints.

What a definition can change is the sequence and nothing else. It selects among
the actions the build registered — `conformance.artifacts`,
`conformance.references`, `conformance.invariants`, `conformance.goals` and
`conformance.staleness` — and an action nothing registers is refused rather than
run. Each action's authority is declared in Go, and the release check is compiled under
`repository.read` and `work-item.read` and nothing else, so no definition can
make it write anything. Each state must handle exactly the outcomes its check can
produce — `conforms` and `diverges` for the four that can refuse a release, `noted` for
`conformance.staleness`, which reports and refuses nothing — so an unhandled
outcome, or a transition on one the check never returns, is refused here rather
than met halfway through a cut. Validation and compilation both happen before the
first check runs, and a definition that is wrong is refused whole rather than
half adopted:

```yaml
schema: 1
id: release-readiness
summary: what this project checks before it tags
initial: artifacts
states:
    artifacts:
        action: conformance.artifacts
        on:
            conforms: references
            diverges: mismatch
    references:
        action: conformance.references
        on:
            conforms: ready
            diverges: mismatch
terminals:
    ready: {}
    mismatch: {}
```

A definition names its own states; `action:` is what selects the check. A state
called `check-artifacts` selecting `conformance.artifacts` is reported as
`check-artifacts`, with the check named beside it, so a renamed sequence reads
against both the file and this build.

A run is recorded durably, one state boundary at a time, under the harness's own
state root, so what a release was held to can be read back afterwards. That
record is the one thing `yoyo conformance` writes — it touches neither the
repository nor the tracker — and nothing prunes them; one is written per
invocation.

## Architectural invariants

The architect's durable constraints live in a second configured directory:

```yaml
product:
  id: example
  repository: .
  invariants: docs/decisions/invariants   # the default; nothing to write down if you use it
```

An **invariant** is a cross-cutting constraint that outlives the work item that
established it — the kind a later change breaks while its own work looks
correct. One Markdown file per constraint, named by its id, with the metadata in
frontmatter and the constraint itself in two required sections:

```markdown
---
id: one-writer-per-item
title: One process at a time acts on an in-flight work item
status: active
established_by:
    - <item-id>
scope:
    - internal/runstate
revisions:
    - action: created
      by: architect
      at: <date>T<hh:mm:ss>Z
      reason: extracted from the decision that added the reservation
---

## Must hold

Every entry into an in-flight run takes the run's exclusive lease first.

## Why

The lease is the only thing keeping two processes off one in-flight item.
```

Only files directly in this directory are read, because the file name is the
identity; a `.md` filed in a subdirectory is reported rather than read. One name
is not read at all: `README.md` is the directory index this home carries like
every other, so it is skipped rather than reported as a malformed constraint, and
`yoyo invariant create readme` is refused because a constraint written there
would be one nobody is held to. `scope`
is optional: an invariant without one is repository-wide and reaches every work
item, and a scoped one is delivered when the work item's prose — or, for the
reviewer, the change itself — names a path it constrains. A missing directory is
not an error; the project simply records no invariants.

Writing these by hand works, and two paths are supported, both of which
validate the constraint, record who changed it and why, and refuse every role
but the architect. The architect writes a new invariant or an amendment of one
from her own conversation, as a document of kind `invariant` in the same block
she writes her designs in: it is confirmed under `approvals.designs`, or put to
the operator where that setting is `human`, and published through its own
reviewed run, in this directory's form, exactly as her designs and decision
records are. `yoyo invariant create|amend|retire` is the manual alternative,
and the only way to retire one. Retirement sets `status: retired` and records
the reason. The file stays and stops being delivered, because an
invariant that vanished leaves whoever read it last month with no way to find out
it was lifted.

A file in this directory that cannot be read as an invariant is **reported and
not delivered**, which is the opposite of how a malformed specification is
handled and deliberately so: half a constraint is not one a developer can be held
to. `yoyo invariant list` names it on stderr, the gap is stated in the prompts
the harness builds, and it is recorded on the work item, so a set that is missing
something never looks complete.
