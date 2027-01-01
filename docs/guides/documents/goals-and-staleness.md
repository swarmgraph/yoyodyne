---
id: goals-and-staleness
kind: guide
title: Goals, what a change upstream leaves stale, and architectural invariants
covers:
    - internal/goal
    - internal/staleness
    - internal/invariant
    - internal/cli/goals.go
checked_at: 3cac36c2e36350a7038cf2b41f98d73be8f4d22b
built: built
parent: documents
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-12T14:00:00Z
    reason: 'Moved from the sections of docs/artifacts.md on goals and the work that serves them, on what a change upstream leaves stale, and on architectural invariants into the guides folder (splitting the artifacts guides, the third piece, yoyodyne-9hg1.4). The text is moved word for word, with an opening paragraph added and its links repointed for the new folder.'
---
# Goals, what a change upstream leaves stale, and architectural invariants

Part of: overview > documents

This guide is for an operator maintaining a project's goals and the
architect's invariants, and for anyone reading what the harness reports about
them. It answers how a work item is traced to the goal it serves and what the
`yoyo goals` commands do, how an attribution is protected from being written
over, what `yoyo stale` reports when a goal or a document upstream changes, and
how an architectural invariant is written, delivered to a run and retired.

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
goals were given identifiers: attribution matched on the exact prose, and three amendments
in three weeks orphaned items or refused admissions, the last of them found
because four admissions failed at intake in front of the operator.

A goal stating no identifier is matched on its words alone, which is the older
arrangement and the one a re-wording breaks. `yoyo goals list` says which goals
those are, and `yoyo goals attribution` says which work items still match that
way.

A goal with an identifier is read whatever the length of its words, because work
names it by the identifier. A goal with none is named by its words, so one over
400 bytes is reported as a goal work cannot name rather than read, and writing a
goals document that states one through the harness is refused when it is
written, naming the goal.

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
is worth reading before a run over a live backlog. With `--from-export` the dry run, and `yoyo goals attribution`
too, read the work items from the tracker's export, `.beads/issues.jsonl`,
instead of the tracker: that is for a developer run, which cannot open the
tracker, and it reads what was true when the run's worktree was made. The
migration itself refuses `--from-export`, because nothing appended to a copy of
the tracker is read.

The witness is what survives a loss; `yoyo goals guard` stops the write that
causes one. It reads a tool call an agent session is about to make and
refuses a shell command running `bd update <id> --notes`, which is where every
recorded loss came from. It refuses every recognized replacement, even one
carrying a `Goal served:` line. An item's notes are append-only: preserve every
earlier note and add a correction with `--append-notes`. It decides from the
command line alone and never reads the item, which is what keeps it from waiting
on a locked tracker in front of every command an agent runs. The one other thing it
reads is a developer run's own record, for [a command the harness
stopped](../checks-and-review-limits.md#how-many-processes-one-run-may-hold) that
the developer has still to be told of. The same guard refuses
`bd update <id> --status=...` with no `--append-notes` on the same command: a
status set with no note saying what moved it is the other silent rewrite, and in
one day it moved four items backwards — two closed on confirmed merges, two
escalated to a person — with nothing on any of them saying so
([the diagnosis of those status rewrites](../../history/diagnoses/yoyodyne-ifd-392-status-rewrites-by-the-carry-out-queue.md)).
The direction of a move is not readable from the command line, so a note is asked
for on every status set there; `--claim` is not a status set and passes. The
harness's own writers already carry the account on the same invocation, so the
rule costs them nothing. The harness gives the
guard to every developer run it makes on the Claude Code backend, which is where
the hook is passed, and runs it in its own executable rather than whichever
`yoyo` the run's PATH finds; an interactive session in your own repository gets it by
wiring the same command as a `PreToolUse` hook on `Bash` in
`.claude/settings.json`:

```json
{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"yoyo goals guard"}]}]}}
```

That command runs whichever `yoyo` is first on the PATH, and a build from
before the guard existed answers it with its list of commands, which Claude
Code takes as a refusal of every shell command without saying why. In a
checkout of Yoyodyne itself, point the hook at `scripts/goals-guard-hook.sh`
instead:

```json
{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"\"$CLAUDE_PROJECT_DIR\"/scripts/goals-guard-hook.sh"}]}]}}
```

It asks the checkout's own yoyo first, the one `make build` writes into its
bin folder. Where the checkout is a linked worktree, such as one the harness
cuts for a developer run, it asks the primary checkout's bin/yoyo next, because
a new worktree has no build of its own and a developer run's PATH may hold no
`yoyo`. It asks the `yoyo` on the PATH only when those are missing or cannot
run the guard.
When none can, it still refuses the command, and its reason names each
`yoyo` it tried by its path and version, says which is too old, and says to
run `make build` in the primary checkout (or the checkout itself, where it is
not a linked worktree) from a terminal outside the session, or to remove or
replace the old copy. Another project can copy the script into its
own `scripts` folder; it looks for bin/yoyo one folder above wherever the
script sits.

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
goal reworded after it closed is what [`yoyo stale`](../configuration/goals.md#what-a-change-upstream-leaves-stale)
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
the [pushes and merges the harness never routes through an agent](../../designs/v1-harness-design.md#what-is-enforced-and-what-is-not):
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
  --established-by <item-id> \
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
