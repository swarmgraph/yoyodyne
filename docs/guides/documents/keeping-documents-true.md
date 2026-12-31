---
id: keeping-documents-true
kind: guide
title: Keeping documents true of the code
covers:
    - internal/artifact
    - internal/doccheck
    - internal/doctree
    - internal/doclink
    - internal/doccoverage
checked_at: 38a46fb4d533997f8e1c64d82817069d6b00d8b8
built: built
parent: documents
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-12T12:57:45.560045Z
    reason: 'Fixes a pointer that broke when this text moved out of docs/artifacts.md (splitting the artifacts guides, yoyodyne-9hg1.3): it said ''yoyo invariant retire'' was described ''below'', but that description stayed in the artifacts guide''s Architectural invariants section, so the sentence now links there. ''In force'' becomes ''no longer applies''. No rule changes.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-12T12:57:45.560045Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5884, for document-5884.1 under the automatic approval policy
---
# Keeping documents true of the code

Part of: overview > documents

This guide is for an operator whose project keeps designs, decision records,
part descriptions and guides that describe its code. It answers how a document
names the code it describes, how the harness notices a document the code has
moved past or one that contradicts the documents around it, what keeping
documents true may spend in a week, what part descriptions, guides and the
overview are, how a document that stopped applying is retired, and what the
document tree check holds every document to.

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
the same part. A run and a review are also handed the parts above it that cover
the file ([part descriptions](#part-descriptions)). `checked_at`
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

Four commands answer from these headers and the target branch's history alone.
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
  ([the configuration guide](../configuration/artifacts.md#where-the-code-is)). Only part descriptions count, because a
  design covering a folder says how a feature was meant to be built rather than
  how its part works now ([part descriptions](#part-descriptions)).
- `yoyo document behind` lists the documents due and how many are
  **current**. Each line opens with how much of the document is built, in the
  words its label has on the dashboard, such as "Partly built". It then says
  **Behind the code** where the last check found the document untrue, **Found
  wrong with the plan** where it is only planned, **Disagrees with another
  document** where it does, and **needs review** where the last check could not tell, where a
  commit after its last check changed code it covers, or where it was never
  checked, with how many days late it is. Code no part description covers is
  due a part description, so it closes by counting those code files, which
  `yoyo document uncovered` names.
- `yoyo document due` lists the documents due, each line opening the same way, in
  the order the scheduled pass takes them, those found wrong first and then those
  that need review, the longest waiting
  first in each, except that a document due only because its header does not
  say whether it is built comes after every other document due for review, and
  one due only because nobody has ever read the code for its mark after those
  ([how much of a document is built](#how-much-of-a-document-is-built)),
  with why each one is due, and closes with the
  week's budget for document upkeep and the line on checks missed that
  `yoyo status` shows ([below](#the-quick-check-after-each-landing)). It says the
  reasons apart, each on a line of its own and only those that hold: "Disagrees with
  another document", with both passages, and "Behind the code", with what the
  last check found. A planned document gives its reason in words about the plan,
  because it does not describe the code yet. While epic mode is on it marks each
  document no open epic covers, by the same test the scheduled pass applies, as
  **held until epic mode ends**, in the words the Design Documents page uses,
  and says under it why in plain words (it answers no open epic or work item
  in one, and no work item in an open epic touches the code it covers) and how
  it is released: you run
  `yoyo document update <name>`, or an epic covering its code is named or
  extended. A held document whose header names no covered code is not offered
  an epic, since no epic can touch code it does not have: it is released when
  you run `yoyo document update <name>`, or when its owner, writing it from
  their own conversation, names an open epic or a work item in one among what
  it answers. A held document stays on the list, and the scheduled pass still
  checks it but does not revise it until then; the list closes by counting how
  many can be worked now and how many are held.
- `yoyo document builds` lists the work items that name a document marked
  proposed or partly built and do not say
  [whether they build it](../configuration/goals.md#the-documents-an-item-builds),
  for the Lead Product Manager to settle.

`yoyo document judge` is the owner's: it records whether an agreed passage holds
([whether a passage has been
checked](../reading-a-document-page.md#whether-a-passage-has-been-checked)).

Each of the four takes `--json`. For a project run by hand, with no supervisor making the
checks, `yoyo document check <id>` makes the quick check of that one document
against the target branch as it stands now and does nothing else: it hands the
lightest model the document and the change to the code it covers since its
starting point ([below](#where-a-documents-change-starts)), or that code whole
where it was never checked, records the answer
in the record of document checks as a person's check, and spends against the
week's budget, refusing once that is spent. Epic mode never refuses it, because
it is your own command rather than something the harness starts.
`yoyo document update <document>` writes a revision of one document
([the scheduled document pass](#the-scheduled-document-pass-and-the-weekly-budget)). The dashboard's Design Documents page lists the same
states and the same count of code with no part description
([the guide on running the dashboard](../running-the-dashboard.md#the-design-documents-page)), and
`yoyo status` says in one line how many documents need an update and how many
a review, which has waited longest, while epic mode is on how many of them can
be worked now and how many are held until epic mode ends, pointing to
`yoyo document due` and the Design Documents page for which, and how many code
files no part description covers. Under it, beside the budget, one more line
says how many checks were missed
([the quick check after each landing](#the-quick-check-after-each-landing)).

Working out where each document stands means asking Git, for each one, which
commits since its last check changed the code it covers. What Git answered is
kept for the next reading in `kept-readings/document-git-answers.json` in the
product's state directory, so a second `yoyo status` with nothing landed asks
Git nothing about covered code. After a landing, an answer is reused only where
the old head of the target branch is on the new head's line of first parents
and none of the commits landed since touched the document's covered paths;
every other document is asked again. Only answers about commits the repository
holds are kept, nothing is kept in a shallow checkout, and `yoyo start` makes
the file as a new build starts. Deleting it costs one slower reading.

### The quick check after each landing

When the target branch moves, the supervisor makes one round of checks at the
commit the branch now stands at, rather than a check for each landing. The
round takes every document behind the code there: one where a commit after its
last check changed code it covers. It hands each one session on the lightest
model of the architect's provider (`execution.model_kinds`) the document whole
and the change to the code it covers since its last check, from the later of
its header's `checked_at` and its latest recorded check up to the round's
commit, with no tools, and the session answers **still true**, **untrue**, or
**cannot tell**, with at most three sentences saying why. So several landings
close together cost one check of each document, and a document a round passed
over is checked by a later round against everything that changed since its
last check. A document never checked is taken where a landing since the last
round changed code it covers, and handed the change since the first of those
landings; otherwise the scheduled pass takes it. The rounds run after the
landings and nothing waits on them. Only one round runs at a time, and a
landing found while one runs is taken by the next.

A round leaves out a document whose own file one of its landings changed,
because that revision was written from the code, and a document whose latest
answer is untrue, because the scheduled pass takes it straight to a writing
turn. A document a landing changed is compared instead with the documents it is
joined to, as [the section on contradictions
below](#contradictions-between-a-document-and-those-it-is-joined-to) says. The documents behind
are checked longest behind first, by when the first commit since its last check
changed code it covers; among documents that fell behind at the same commit,
part descriptions first, then designs and specifications, then decisions and
guides, then anything else, and then by path.

A document over 64 KiB is checked section by section: it is
cut at its headings into at most four parts of at most 64 KiB each, and each
part is one session handed that part and the same change, told which part it
holds. The document is still true only where every part is; one untrue part
makes it untrue, naming the part, and the parts after it are not asked; any
other part that cannot tell, or was not asked, makes it cannot tell. Each part
counts as one check against the limits below, and a document whose parts the
round's remaining checks cannot all cover is not begun. A document with one
section over 64 KiB, or one that needs more than four parts, is recorded as
cannot tell and nothing is sent.

A change to a document's code since its last check over 64 KiB is checked in
parts the same way: it is cut between files into at most four parts of at most
64 KiB each, and each part is one session, handed the document, or each part of
it where the document is checked section by section, and told which part of
the change it holds. The answers combine as a large document's parts do: one
untrue makes the document untrue and the sessions after it are not started; any
cannot tell makes it cannot tell; only every session finding it still true
makes it still true. One file whose own change is over 64 KiB is shown whole as
it stands at the round's commit, where that fits in 64 KiB; otherwise it is
named as changed but too large to show, and the session holding it can answer
at most cannot tell, whatever it says. No document makes more than 8 sessions,
counting the document's parts times the change's parts. A document that would
need more, or a change that needs more than four parts, is recorded as cannot
tell with that reason, and nothing is sent. Such a check is marked as too
large to send, and leaves the document where it was
([below](#where-a-documents-change-starts)).

A document whose latest check sent nothing because something was too large
is not among a round's ordinary checks. Once those are made, the round takes
such documents with the checks it has left, the one waiting longest first,
and each may take up to 24 checks, begun only where they all fit in what the
round has left. The round first hands it the change from its starting point,
cut into parts of at most 64 KiB as above but into as many as the 24 allow.
Where that needs more than 24, it hands the files the document covers whole,
as the round's commit holds them, cut between files into parts of at most
64 KiB, and the session is told to judge the document against that code; a
file over 64 KiB is named as too large to show. A check of the files whole
has seen everything, so a still true answer clears the document. Where
neither fits, the document is recorded once as too large to check even in
parts, naming both sizes and saying it should cover less code or be split;
it stays at needs review, and no round tries it again until the code it
covers, or its own file, changes. These checks are held to the week's budget
and the quarter kept for the daily pass like any other. `yoyo document check` is not cut
this way: it sends a change of at most 32 KiB in one session. For a larger one
it sends nothing and records nothing, and says that a round of checks, made
when the target branch moves and at least once an hour, checks the document in
parts, and roughly when, in your local time.

One round makes at most 48 checks against the code; the documents past that
stay behind and come first in the next round. A round makes no check once less
than a quarter of the week's budget for document upkeep is left, which is kept
for the scheduled pass's writing turns, except in a week with no limit. A
provider with no lightest model makes none. Besides the rounds made when the
branch moves, a round is made once an hour while nothing lands, so documents a
busy hour left behind are checked in a quiet one, and at the supervisor's first
look after it starts. Each round that finishes writes down the commit it was
made at in the record of document checks, so a supervisor that restarts, as it
does when it moves onto a new build, asks about contradictions for every
landing since. A supervisor starting with nothing written down starts from
where the target branch stands. No round is made while the state is being moved
to the new home; the first one after the move takes everything that landed
meanwhile. Every document behind the code is checked
whether or not epic mode is on, inside the open epics or outside them, and so
is the question about contradictions below. Only where the record of the named
epics cannot be read is no document checked. A document a round did not check
is simply behind the code, and listed as needs review.

Each round that finishes adds one line to the record of document checks: the
commit it checked at and when, how many documents it found behind the code,
how many of them it checked, and how many it left over, counted by why: the
round reached its 48 checks, what is left of the week's budget is the quarter
kept for the daily pass, the week's budget is spent, or the document or the
change to its code is too large to send. It also counts how many documents
recorded earlier as too large it checked, and how many it recorded as too
large to check even in parts. A round that fails, or that the
supervisor stopping cuts short, adds no line, and the next round takes its
documents. The line records what happened and nothing waits on it.

`yoyo status` and `yoyo document due` read those lines and show one line about
checks missed, such as:

```text
document checks: 41 documents are behind the code with no check since their code changed, the oldest since Dec 24 09:12 PST; in the last 24 hours, 612 checks were made in 29 rounds, 37 documents were left for a later round because a round reached its limit, and 3 documents were too large to send
```

The first count is every document whose covered code changed after its last
check, with when the oldest of them fell behind. The rest adds up the rounds
of the last 24 hours, each round counted on its own, so a document two rounds
left over counts twice. Times are in your local time with the zone named.
Where nothing was left over, the line says so in those words; where a round
left documents because of the budget or the part of it kept for the daily
pass, it says when the next week's
budget begins. Where the rounds checked documents recorded earlier as too
large, or recorded any as too large to check even in parts, it adds how many.
Where documents are left for a later check because they or the change to
their code were too large to send, it ends by saying how many, and which has
been left longest and since when. `yoyo document due --json` carries the same figures under
`missed_checks`.

Each answer is added to the record of document checks, one line per check in
`document-checks/` under the product's state folder; nothing in the repository
changes. The last check of a document is the later of its header's
`checked_at` and the record: still true moves it to the round's commit, so the
landings up to it no longer count as behind. A check older than the document's latest
revision says nothing about it. What each check cost is in the cost log under
the phase `document-upkeep`, named by the check, and counts in every total of
that log.

#### Where a document's change starts

Every check against the code records where the change it was handed starts:
the commit, under `from`, or that it was handed the covered files whole, under
`whole`. That commit is the document's starting point, and the next check is
handed the change from there.

A check that sent nothing, because the document or the change to its code was
too large, is marked `too_large` and records the `from` it would have been
handed. It never moves the starting point forward, whether a round, the daily
pass or `yoyo document check` made it: the document stays at needs review with
that check's reason, behind the code from that `from`, so the next check that
sends something is handed the large change too, not only what landed after
it.

A still true answer clears a document only where its check saw everything
since the starting point: its `from` is that starting point or an earlier
commit on the target branch, or it was handed the covered files whole. Any
other leaves the document at needs review, saying it was checked against a
later change only and naming the starting point whose change is not checked
yet, and the weekly header landing moves nothing on it. In normal working this
does not happen, because every check starts from the starting point; it keeps
a wrong starting point from clearing a document.

Lines written before checks recorded `from` are read, not rewritten. A cannot
tell that spent nothing and was no writing turn is read as a check that sent
nothing. Its starting point is the commit of the latest earlier check of the
same document that sent something, or, where there is none, the header's
`checked_at`, or, where the header has none, the covered files whole. Every
later check that sent something is held to that starting point until one has
seen everything since it, and an old line that does not say where its change
started is not taken as having seen it, so a run of old still true answers
after such a line clears nothing.

### Contradictions between a document and those it is joined to

When a landing changes a document, the supervisor asks one more question on the
same lightest model, before any check against the code: do this document and any
document it is joined to contradict each other? It is compared, in this order,
with:

1. those above it in the document tree: its parent, its parent's parent, and so
   on;
2. those directly below it;
3. those its header names under `supports`, such as the goals a design serves;
4. those its text links to, invariants included. A link to anything else, such
   as code, a folder's index or a retired document, is passed over.

It is never compared with a document only because that document names it. The
session is handed the landed document and those, each once and labelled with how
the two are joined, with no tools, and names each contradiction with the two
passages. A landing of documents alone is asked this too, and a document joined
to no other is asked nothing. A document over 64 KiB, or one that would take
the question past 256 KiB in all, is left out of the question and so out of what
it settles, and the answer says which were left out.

A contradiction marks one of the two documents as **needs update** on the record
of document checks, quoting both passages and naming the commit they were read
at. Which one depends on how they are joined:

- **By the tree**: the lower of the two.
- **One names the other under `supports`**: the one that does, because it serves
  the other.
- **Only by a link**: the one whose kind ranks lower. Highest first, the kinds
  rank: the brief, goals, non-goals and rules; invariants; decisions; part
  descriptions, designs and specifications; the overview and guides. Where the
  two rank the same, the document that landed is marked.

A product document (the brief, the goals, the non-goals or the operating rules)
is never marked: the other of the two is marked instead. Where both are product
documents neither is marked, because the Lead Product Manager owns both and the
document upkeep turn, which writes as the architect, may revise neither. Such a
contradiction puts neither document at **needs update**, is in no count below,
and starts no writing turn. It is shown on [the pages of both
documents](../reading-a-document-page.md#conflicts), and the harness files one
warning for the Lead Product Manager, quoting both passages and naming the
commit. Finding the pair again while it still stands files nothing more; one
recorded by a build from before this is reported once, the first time a later
question finds it again. Where the report cannot be filed, the question's line
on the record says so and why, and it is not tried again while the pair stands.
Where the two are not joined by the tree, the contradiction
says how they are joined wherever it is told, such as "queue says in its header
that it supports v1-goals" or "queue links to lease".

It is a finding on the same record, not a new list of waiting work, and nothing
refuses a change or a landing for it. It stands until the marked document, where one is marked, is revised, until a later question about the same two
documents finds they no longer contradict, or until the document upkeep turn
on the marked document answers it without a revision, as the scheduled pass
below describes. A reply that cannot be read
settles nothing. A landing may ask at most 12 such questions, counted apart
from the round's checks against the code, so neither takes the other's calls;
they spend from the week's budget, and stop at the same quarter kept for the
scheduled pass, like any other check; its line
on the record is written at a version of its own, so a build from before the
question skips it.

The count is shown in every place a document's standing is shown: one line at
the top of every role's turn, naming those covering code and what each
contradicts, and, while epic mode is on, naming apart from them every
contradicted document no open epic covers, which is held until epic mode ends
and which the document upkeep run does not revise until then, with what each
contradicts and how it is released; under each covering document in a developer run's briefing,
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
from its starting point ([above](#where-a-documents-change-starts)), or that
code whole where it was never checked, with no tools. Where a check found it
untrue, the change starts one commit before the commit it was found untrue at,
so the change that made it untrue is included; where a check that sent
something could not tell, it is handed again the change that check was
handed.
It answers like the quick check: **still true** clears the document from the
list, **untrue** leaves it at needs update with what is wrong, and **cannot
tell** leaves it at needs review. The answer is added to the record of
document checks, marked as the scheduled pass's, and its cost to the cost log
under `document-upkeep`. A document over 64 KiB is settled section by section,
as the quick check does it, each part one of the pass's sessions; `yoyo
document check` does the same. A document that covers no code, one whose
change since its starting point is over 64 KiB, one too large to cut into four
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

#### How much of a document is built

The mark a page or a list shows, Planned, Partly built or Built, is worked out
each time from the last answer and what has happened since. The last answer is
the newer of the value the document's owner last set in a revision and the
newest one the scheduled pass found by reading the code. A planned document
reads Partly built once work recorded as building it
([which items those are](../configuration/goals.md#the-documents-an-item-builds))
has landed since. A built one reads Partly built while such work admitted since
is unfinished or has landed. Where that work closed with nothing landed, it
reads Built again. Where the work items or what landed cannot be read, each mark
is what was last said of it, and the list, `yoyo status` and the page say so.

A mark is in question, and the document due for that, where:

- all the work recorded as building it is finished and some of it has landed
  since the mark was last answered;
- a check finds the document untrue;
- a revision changes what an agreed passage says and does not set the value, on
  a document partly built or built;
- it is planned or partly built and nobody ever read the code for it. These are
  read last, after everything else the pass does.

The pass then reads the code once for it, on the cheaper model, handed the
document, the work recorded as building it and up to 12 files at a time that it
asks for, in at most four calls. It answers Planned, Partly built with a sentence
on what is missing, or Built, and that is the mark from then on. An answer is no
check against the code and clears nothing else. Where the reading finds the
document says something false about what is built, the document needs an update.
Where it cannot tell, the mark stays and the document is left for its owner with
the reason. So is a document over 64 KiB, which is not read. Neither is read
again until something new puts its mark in question, or, for its size, until it
is revised.

A document a check found untrue is read before its writing turn, which is handed
the answer and waits where no reading is left. Every document is read, inside the
open epics or outside them, so one due only for its mark is not held until epic
mode ends. While you have paused the harness with `yoyo pause`, or whether you
have cannot be read, no reading is started, and the log says why.

#### Revising a document found untrue

A document found untrue is then revised in a conversation of the architect's
own kept for document upkeep, beside her ordinary one. A document whose latest
answer is untrue, with nothing it covers changed since, goes straight there
with no further quick check. So does a document found to contradict another
document, whether or not it covers code, with no writing
turn taken on it since the contradiction was found: a check against the code
says nothing about the contradiction, so the turn is handed both passages as
what was found wrong, and is told it may answer in one of three ways. It may
write a revision, and the document then waits for that revision to land, which
ends the contradiction. It may find the two passages do not really disagree,
writing no document and saying so on a line beginning `They agree:` with why,
which settles the contradiction at once. Or it may find this document right
and the other wrong, writing no document and saying so on a line beginning
`The other is wrong:` with what is wrong in it: the contradiction then moves
to the other document, which is marked **needs update** with that reason, and
the first leaves the list. A line beginning `Still true:` is none of these
answers on such a turn: it says only that this document is right, which is
true both where the two agree and where the other is wrong, so it settles
nothing, and the contradiction stays on the document for the architect, with
that reason recorded. Each answer is added to the record of document
checks with its reason. Two contradictions are not moved, and stay on the
document for the architect, with the reason recorded: one already moved there
by a turn on the other document, so the two are never sent back and forth; and
one whose other document is a product document (the brief, the goals, the
non-goals or the operating rules), because a contradiction is never marked on
a product document, as [the section above on
contradictions](#contradictions-between-a-document-and-those-it-is-joined-to)
says. Each document is one turn of that conversation,
started in a fresh provider session, on the same cheaper model, handed the
document whole, what was found wrong, and the change to its code. A document
over 64 KiB is revised one section at a time: the turn is handed the part the
check found untrue, cut at its headings as the check cut it, and writes a
revision naming one heading in that part, which replaces that section, its
subsections included, and leaves the rest of the document as it is. A
document has one waiting revision at a time, so a turn revises one section;
once the revision lands the document is checked again, and another untrue
part is found and revised then. A large document found untrue by a check that
does not say which part is checked again section by section first. One that
cannot be revised this way, because one of its sections alone is over 64 KiB
or the part found untrue has no heading whose whole section lies inside it,
gets no turn: it stays at needs update with that reason, for the architect,
and is not tried again until the code it covers changes. It has no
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
every conversation has, with a document that only waits in the merge queue
taking none, and its own count of returned runs, so it never takes
the architect's places or holds her ordinary conversation. When all eight are
taken, the pass starts no more writing turns, but goes on checking the
documents that need review and records their answers. A document it then
finds untrue stays at needs update for the next pass, and the documents due
stay listed; `yoyo status` says so under the documents due line.

One pass makes at most 40 calls for checks and takes at most 20 writing
turns, each bound counted on its own: a check is one call on the lightest
model and costs little, while a writing turn runs on the standard model and
costs more. A document checked section by section makes one call for each
part. It makes at most 20 readings of
[how much is built](#how-much-of-a-document-is-built), counted apart from both,
the longest in question first. What a bound leaves waits for the next pass, and
the log says how many documents were not read. No pass starts while the
state is being moved to the new home; the day's pass starts once the move has
ended. It runs once a day whether or
not epic mode is on, and checks every document due, inside the open epics or
outside them. While epic mode is on it starts a writing turn only for a
document inside an open epic, by the same test a document written then is held
to: it answers an open epic or a member of one, by the work item its latest
revision's reason names first, or it covers code such a member touches. A
document outside that a check finds untrue stays at needs update with what the
check found, and the supervisor's log says how many it left without a turn; it
is rewritten once epic mode ends, once an epic covering its code is named or
extended, or when you run `yoyo document update` for it. Each turn the pass
starts is told what keeps its document inside. If epic mode still refuses the revision that turn writes, the document
stays at needs update with the refusal recorded as what was found, gets no other
turn until the code it covers changes, and the architect is sent one report at
warning naming the document, the epic or member it was chosen for and the
refusal's words, because the pass chose the document by the same test the
refusal applies, so the refusal is a fault in that choosing. When it last ran is read from the record, so a restart does not
run it again within the day once it has settled anything.

The supervisor's log line for a pass counts only what happened: the documents
whose check answered, the revisions written, and, separately, each check that
could not be made and each writing turn that failed, with why. A failed turn
counts against the 20, because it was taken, but it is never counted as a
revision. When the provider refuses a call because a usage limit is closed,
the pass stops there: it takes no more checks or turns, records nothing for
the refused call, so every document due stands as it did, and counts none of
the calls it did not take against the day. The log says which limit, when it
lifts, and what the day has left, and the pass runs again at that time, or an
hour later where the provider named none, with the checks, turns and readings
the day had left. A restart while the limit is closed forgets that time and runs the
pass as the record says, which meets the limit with one refused call and waits
again.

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
([configuration](../configuration/artifacts.md#documentsupkeep_weekly_budget)), or, left
unset, a tenth of the previous week's known provider spend, and no limit in a
project's first recorded week. The week is the one the weekly cost figures
count, Monday to Sunday in Pacific time. The pass starts a writing turn only
where what is left covers the larger of that document's last upkeep cost and
one dollar, a reading only where it covers the larger of that document's last
reading and one dollar, and a check only where something is left that covers what that
document's last check cost. `yoyo status` says the budget under the documents due line: what is
left and where the limit comes from, or, once it is spent, that the documents
due wait until the next week begins, and when.

### When the scheduled pass is refused its start

Each time the pass cannot start, such as when the documents or the
configuration cannot be read, the try and its reason are added to the record of
document checks.
From the second such try in a row, across restarts of the supervisor, `yoyo
status` lists it among the problems, with the latest reason and since when, as
the development manager's to look into. It goes once a pass starts.

A weekly header landing that is refused or fails never stops the pass: that
day's checks and writing turns go ahead. The refusal and its reason are added to
the same record, and the next daily pass tries the landing again. From the
second pass in a row whose landing was refused, `yoyo status` lists the landing
among the problems, apart from a pass that did not start, as the development
manager's too. It goes once a pass runs without its landing being refused.

### The weekly header landing

The first scheduled pass of each week that finds anything to change makes one
landing that brings document headers up to date, and changes three things and
nothing else:

- `checked_at`, in the header of every document whose latest check in the
  record found it still true at a later commit on the target branch than its
  header names, made after its last revision, moves to the commit the check
  was made at; a header that records no `checked_at` keeps none, and one whose
  document was revised on the target after that check is left as it is, because
  nobody checked the new text there;
- `built` is written into a header that has none, where that check recorded
  the value an upkeep turn gave (above), under `checked_at`. Where a reading of
  the code answered with another value than the header holds, that value replaces
  it, as long as the text on the target branch is still the one that was read and
  the owner has not set the value since;
- the `Part of` line under a document's title is written afresh where it no
  longer matches the chain of parents, as when a document was placed under a
  part description before that part was placed itself, so its owner does not
  have to write it again. No revision is recorded for it.

An invariant is left as it is.
While epic mode is on, the landing covers documents outside the open epics too,
because it records checks and changes nothing a document says. Its run is
recorded as started outside the epics (`outside_epics` on the run's record), and
no epic's progress or budget counts it.
The landing is the harness's own run: no role wrote it, no conversation holds
it, nothing is confirmed, and no document's revision log gains an entry. It
holds one of the document landings (`execution.document_landings`) and never a
developer seat, runs the declared document checks, and is reviewed
independently. Before any check runs, the harness refuses it where any file
differs from the target's copy in more than those three changes named for it,
including any change of `built` other than the one named for that file, or where it changes a
file it names no move for, and its reviewer, and the merge queue's reviewer of
its candidate, are told to refuse the same. In the merge queue it
is a document, so it never starts ahead of code already waiting.

What became of it is added to the record of document checks: that it started,
with its moves; once it lands, each file with the commit its `checked_at` moved
to, the `built` value written and the `Part of` chain written; or that it was handed back, with why, in which case every header stays as
it was.

At most one header landing merges each week. How often it is tried depends on
why it was handed back:

- One handed back only because it no longer merges, since something else landed
  first, does not count as that week's. It is made again within ten minutes,
  without waiting for the next daily pass: its moves are worked out afresh from
  the target branch, and it is checked and reviewed whole, as a run of its own.
  Before that the old run's pull request is closed and its branch and checkout
  are removed. At most three tries start in a day, the first included, one open
  at a time. After the third the next starts the next day, until one merges or
  the week ends. It takes no special place in the merge queue and holds no
  files. No person has to do anything.
- One stopped by a failed check or its review, or by anything else, is not made
  again that week; the next week's first pass works its moves out afresh.

`yoyo status` shows a landing that no longer merged as handed back, with what
changed first and when it is made again. That holds too where the merge queue
could not write the hand-back on the run: the harness writes it there itself.

A run is never run again. One that stopped may be answered by the
development manager with `wait`, `escalate` or `retire`
([deciding what becomes of stopped work](../conversation/deciding-stopped-work.md)),
and before the next landing is worked out, the harness retires any earlier one
still stopped. Retiring one handed back because it no longer merges ends that
run, not the week's tries. A retirement closes its pull request,
deletes its branch, removes its checkout, ends the run so the document landing
it held is given back, and is recorded on the run; the landing is then
recorded as handed back, naming the retirement. A landing that ended without
landing has its pull request closed by the next maintenance sweep, with a
comment saying why, before it is decided or retired
([clearing up after interrupted runs](../clearing-up-after-interrupted-runs.md)). A week with
nothing to move is recorded as such, and no landing is made for the rest of it.
A landing waiting for a free document landing records nothing and is
tried again at the next day's pass, or within minutes where it is being made
again, and a run left unfinished by a restart is continued, or ended, within
minutes. It moves the headers of documents
inside the open epics and outside them alike, because a moved header records a
check and changes nothing a document says. It is
not made where the project keeps its documents in a companion intent
repository, or where the project does not integrate automatically. That is no
refusal and no problem on `yoyo status`: the pass adds one line for the week to
the record, saying the landing was not made and why, and goes on to its checks.

The first list starts from the review that read every design against the
code: each design its summary's verdict table calls partly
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
named as left out, and one that fits only in part is marked as an excerpt. What
the run was sent keeps those words, so
[`yoyo invocations`](../following-a-run.md) shows them afterwards.

Of the part descriptions, a run and a review are handed the one closest to each
file, and also each part description above it in the document tree that covers
the same file, the closest first. A part above that does not cover the file is
not handed over for being above it. Which part a file belongs to does not
change: it is still the closest one alone. The rules under "Rules that must
hold" in every part description handed over hold for what a change adds or
changes. The developer is told to follow them, and the reviewer reports a
change that breaks one as
[a major finding](../work/what-the-reviewer-is-shown.md#what-the-reviewer-is-shown-and-how-its-verdict-is-read).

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

`README.md`, `docs/configuration.md` and docs/README.md are not guides and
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
was filed in (docs/history/designs, `docs/history/decisions`,
docs/history/parts, docs/history/guides, docs/history/product), sets its
status to retired, clears its `covers`, its `checked_at` and its `parent`, and
records the reason as its `changed` line. It lands like any other document,
through a reviewed run, as one change that removes the file from its home and
adds it to the history folder; it is confirmed under the approval setting of
the home it was filed in, so retiring a goals document waits on you.

A retired document's id still resolves: an approval, a note or a work item that
names it still finds it. It is never revised or approved again, never handed to
a run, and never asked about after a landing, because it no longer applies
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
`yoyo invariant retire`, which
[the guide to goals, staleness and invariants](goals-and-staleness.md#architectural-invariants)
describes.

## The document tree check

`make test` holds the documents to one tree under the overview, calling no
model (`internal/doctree`, run over this repository by
`TestThisRepositoryDocumentTreeHolds` in `internal/cli`). The tree is every
document in force outside `docs/history`; invariants, directory indexes and the
history folder sit outside it. It checks that:

- every document but the overview names one parent, and that parent is a
  document in the tree;
- no chain of parents loops, and every document is reached from the overview;
- each parent links to each of its children, reading links a paragraph at a
  time, so a link whose text wraps onto the next line still counts;
- each document's text below its header is within its level's limit: 12 KB for
  the overview, 16 KB for a part description and the product home, 60 KB for
  everything else;
- a child covers only code inside what its parent covers, except a child of
  the overview, which covers nothing, a guide, and a design, decision or
  specification directly under a part description: their covers say which
  code sends them to be read again after a landing, not which part a file
  belongs to, so they may reach past their parent's. A part description under
  another part, and a document split out of another document, are still held
  to it;
- no code file is covered by two part descriptions, read by the most specific
  entry: a part naming the file, or a pattern matching it, takes it from a part
  naming its folder, so only two equally specific entries break the rule;
- every file ever added under `docs/history` still holds what the landing that
  added it put there, and has no uncommitted change. The adding commit is read
  along the target branch's line of landings. A landing is that commit together
  with the commits straight after it on the line whose message carries the same
  `Run:` line, and the file is judged against the last of them, so a run whose
  commits the target branch was moved straight onto may finish a file over
  several of them. A commit with no `Run:` line, such as one a person made, is a
  landing of its own, and a commit naming another run ends the landing; a
  landing made by a merge commit is that one commit, and is judged as before.
  The check judges what the folder holds rather than each commit: an edit later
  put back exactly passes. A file the change in hand
  adds, one that the commit it starts from (its merge base with `origin/HEAD`,
  `origin/main` or `main`) does not hold, is not judged, so a run may finish its own file
  over several commits;
- each `Part of` line matches its chain of parents.

That every link outside `docs/history` resolves is the link check's, which
`make test` already runs. Both checks read links the same way: a paragraph at a
time, meaning lines with no blank line between them, outside code blocks. A
link's text and a code span may wrap across lines; a link's address may not,
and a broken link is reported at the line its address starts on.

While any document has no parent, the tree rules are logged and fail nothing,
so documents are placed one landing at a time. From the landing that places the
last one they fail `make test`, except three that stay reported only: how many
code files no part description covers (every tracked file outside `docs/` but
tests and testdata folders), a `Part of` line that no longer matches, which
the harness mends, and a parent missing its link down to a child, because a new
document and that link land separately and whichever lands first would
otherwise fail. The history rule fails from the start. A checkout made
without its whole history, as a CI checkout usually is, lacks the commit that
added some files; for each of those it says it could not tell whether the file
was edited and passes over it, and it still checks what is uncommitted. The
merge queue's checks run with the whole history, so they hold the rule on every
landing.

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
