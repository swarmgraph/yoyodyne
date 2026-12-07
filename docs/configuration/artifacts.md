<!--
Landed by yoyodyne-ifd.117.2, tranche 2 of the configuration.md split, and
brought up to date with docs/configuration.md by yoyodyne-ifd.117.9, which left
that file unchanged. 117.9 carried across the old file's current wording for
every section here and added the two sections written under Product
specifications since the split: Where the code is, and
documents.upkeep_weekly_budget. Where this guide had been edited after the
split and the old file had not, the newer wording here was kept.

"What Yoyodyne itself carries" names ../configuration.md rather than this
guide: HarnessShippedDocumentation in internal/contextbundle/product.go still
lists docs/configuration.md and none of the guides.

"The configuration index ... lists the other guides" below is a forward claim:
configuration.md becomes the index in a later piece of the split.

Links: a relative path out of docs/configuration/ gains a ../ prefix, and a
link into a section a guide now holds points at that guide.
-->
# Configuring artifact homes, identity, and ownership

Where every role reads the product's intent from, which files count as code,
what keeping documents true may spend in a week, what identifies a document, how
an approval is recorded, who may change which document, and what a developer's
change is refused from touching.

[The configuration index](../configuration.md) lists the other guides.

## Product specifications

**Every role reads the specifications directory as authoritative product
intent, and reads all of it.** That is the operator's direction of 2026-09-27 —
"everything in docs/product is authoritative" — and it is what the directory is
for: one configured place the product's intent is written down in, near the top
of the configuration, directly under `version`.

```yaml
product:
  id: example
  repository: .
  specifications: docs/product   # the default; nothing to write down if you use it
```

Every document filed there is carried, not a fixed pair: the brief and the goals,
the non-goals, and anything else the owner files there. The management
conversations — the Lead Product Manager, the architect, the development manager,
and a program manager — are briefed with each of them under the heading
`Authoritative product intent`, and every developer and reviewer is handed them
the same way after the work item it is given, the reviewer reading each as the
change's base commit holds it. The work item is what a run is for and is carried
first; the home is read next and takes at most half of what the run's context
has room for, so a large home still leaves the item's own references room, and a
document that does not fit is named rather than silently missing. A document the
item names that the home already carried is not carried twice. A `README.md`
there is read as the directory index it is, and what it says about ownership —
which role owns what is filed there, and that every other role proposes rather
than edits — is delivered as a rule rather than as description.

Every document there is also [an artifact](#artifact-identity-and-metadata), with
the identity and the approval the goals have: one that is neither the brief nor
the goals is governed by `approvals.goals` rather than by `approvals.designs`,
because it is product intent by where it is filed. And two documents there that
contradict each other are reported by
[`yoyo stale`](../guides/configuration/goals.md#what-a-change-upstream-leaves-stale), naming both.

A **specification** is one Markdown file that opens with an introduction saying
what the thing is and why it exists, and states the goals that serve it after
that introduction:

```markdown
# Bounded runs

Yoyodyne runs one bounded work item at a time, because a change nobody can
review is not a change anybody can trust.

## Goals

- A run integrates only behind [protected paths](#protected-paths-in-a-developers-change),
  deterministic checks, and an independent review.
- A run that cannot finish leaves its work recoverable rather than lost.
```

The directory is walked to any depth, and every `.md` file inside it is a
specification, with one exception: a `README.md` is a directory index rather than
a document stating anything, so neither the shape above nor
[artifact identity](#artifact-identity-and-metadata) is asked of it, and it is not
counted as a specification. It is still read into the context, under a heading of
its own, because what is filed in a directory is worth knowing to whoever is about
to write the first document into it.
A non-goals document — one whose frontmatter records `kind: non-goals`, or
failing that one named `non-goals` — is held to its own shape rather than to
the specification's: an introduction saying what it bounds and why, then what
the product will not do under a `Non-goals` heading. It states no goals, and it
is not reported for that; one that states no non-goals, opens with them, or
leaves the section empty is reported exactly as a specification is. A rules
document — one whose frontmatter records `kind: rules` — is held to the same
shape with its rules under a `Rules` heading. Everything
else has its prose checked for the introduction-then-goals shape above, and its
identity — the frontmatter naming its id, kind, status, and what it supports — is
checked separately, by [artifact identity](#artifact-identity-and-metadata).
The two are read by different things and reported differently, so a
specification with a malformed id is still read as intent, and one with no goals
still has an id everything downstream can refer to it by.

That shape is checked rather than merely described, because the goals are what
downstream work is kept consistent with and goals with nothing behind them are
not traceable to anything. A specification that does not follow it — no goals, no
introduction before them, or an empty goals section — is **reported and still
read**. `yoyo chat` names it on stderr when the conversation opens — and in the
conversation itself when `/refresh` reads the specifications again — and it is
listed for the Lead Product Manager alongside the specifications themselves. Refusing
to load it would silently lose intent somebody wrote down, which is worse than
loading intent in the wrong shape and saying so.

An empty or missing specifications directory is not an error either. The
conversation says that product intent is not written down, which is a true
statement about the repository rather than a reason to fail. A directory holding
nothing but the indexes `yoyo init` wrote is that same directory: an index states
no intent, so it is not counted as a specification and the conversation still
says intent is not written down.

The context also states, in so many words, what the directory records of the two
documents intent is written in: the **brief** saying what the product is and who
it is for, and the **goals** that serve it. Each is named with roughly how much
prose it carries, and one that carries almost none is called a placeholder — a
count beside the verdict, because how much a short document needs to say is a
judgment. A document's kind comes from the `kind:` in its
[frontmatter](#artifact-identity-and-metadata) when it has one, and from what it
is called when it does not, so a brief written by hand before anything was said
about identity still counts as one. Goals stated in the brief's own `Goals`
section count as the goals when there is no goals document — that is where the
shape above already puts them, and a project that wrote them there has written
them; once a goals document exists, that document is what the goals are read
from and the brief's section is not named beside it. What the Lead Product Manager
does with that signal is the [persona's](../guides/configuration/agents.md#personas) — the built-in one opens a
project with no brief or goals by asking what the product is for and offering to
draft them, and a project that wants something else replaces that guidance like
any other part of the persona.

### What the Lead Product Manager sees besides them, and what it does not

**The specifications directory, the tracker, and a description of what the
product ships today.** That last part is the documentation your project names,
and the help every command prints. It is carried in a section of its own,
labeled as description of the implementation as built and never as authority
about intent. That is the whole of what is delivered in its context: no source
and no design document arrives there, and nothing runs a command. What it may
additionally do is [read one named path at a recorded commit](../guides/configuration/agents.md#reading-the-repository-from-a-conversation)
— a source file or a design among them — which arrives under the same
description-not-intent label, one path at a time, and only when it asks.

**Which documents those are is `product.shipped_documentation`**, a list of
Markdown files relative to the repository:

```yaml
product:
  id: example
  repository: .
  shipped_documentation:
    - README.md
    - docs/handbook.md
    - docs/operating.md
```

It is a named list rather than a directory for the same reason the set is
narrow at all: a walk would sweep in the design document and the decision
records, which say how the product is built and are the half of `docs/` that
made description reachable as intent in the first place. Each entry is confined
to the repository like every other product path and must be Markdown; a path
naming nothing is simply not carried, and the section says which of them it
found. The list is replaced wholesale rather than merged, as `checks` is.

**There is no default, and that is the point.** A project that names none is
shown none, and the section says so — that what the product ships is not
written down here, rather than that the repository holds no documentation.
Yoyodyne's own documentation layout is twenty-two generic paths (`docs/work.md`,
`docs/guides/reporting/what-the-work-cost.md`, `docs/operations.md`, and nineteen
more), and a repository
that happens to hold a file at one of them means something else by it. Handing
those to an adopting project's Lead Product Manager labeled "what the product
ships" is a stranger's prose arriving as description of your product, so the
harness does not do it: **that set applies only to Yoyodyne's own repository**,
which it identifies by the Go module that repository declares, and every other
project is shown what it names and nothing else.

**What Yoyodyne itself carries**, from that set, is `README.md`; the six
operator documents the README split put beside it — [the conversation guide](../guides/conversation/the-conversation.md), every file of it, [how work flows](../work.md) with the guides moved out of it under
`docs/guides/work`, [what comes back to
you](../guides/reporting/README.md), every file of it and what is still in `docs/reporting.md`, [artifacts, goals, and invariants](../artifacts.md),
[operations and recovery](../operations.md), and the four guides to [working on yoyo
itself](../guides/developing-yoyo/running-the-checks.md): running the checks,
[what the checks hold](../guides/developing-yoyo/what-the-checks-hold.md), [cutting a
release](../guides/developing-yoyo/cutting-a-release.md) and [the tracker version CI
pins](../guides/developing-yoyo/the-tracker-ci-pins.md) — and [the configuration reference](../configuration.md). It lives in
`HarnessShippedDocumentation` in `internal/contextbundle/product.go`, and it is
deliberately narrower than the README's [further-reading
index](../../README.md#further-reading): the provider-plugin format, the
coined-term register, the Slack setup, the release notes, the setup skill, and
the design are all reachable from there and none of them is carried here. So
adding a document to that index does not thereby show it to the Lead Product
Manager — the set has to name it, and a test holds the set to documents this
repository actually has, because a path that stops resolving is a surface the
Lead Product Manager silently stops being given.

**The set has a ceiling, and a margin under it that warns.** The
documents are carried in full — that is the Lead Product Manager's decision, taken
on yoyodyne-ifd.240 and kept on yoyodyne-ifd.403 — and what they add up to is
measured against `ShippedDocumentationCeiling` in the same file, which is set
well above what they are today and marks the point at which the briefing's
token cost is a product question again; the constant's comment says what that
cost is. Inside `ShippedDocumentationMargin` of it, `make test` prints a
`WARNING:` line after the suite — printed there deliberately, since
`go test ./...` discards what a passing test says — every conversation that
opens says so on stderr, and the briefing itself says so to the role, naming
the room left and the reduction (yoyodyne-ifd.117.4) that buys more; nothing
fails. Only reaching the ceiling fails the test. The set's size is written down on every pass, whatever
its standing: the briefing states it, the conversation's record keeps it with
the picture it was taken for (`yoyo agent list` prints it beside the picture's
commit), and a refresh records it on the event. Over the three weeks to
2026-09-19 the ceiling was a budget the set was always within bytes of, raised
four times, and every documentation edit failed the gate on a sentence
unrelated to it; a reported margin under a distant ceiling is what replaced
that.

The label is the whole of the arrangement, so it is worth reading twice. The
specifications are the only statement of what the product is for; nothing in the
shipped-surface section revises that, however emphatically it is written. Where
the two disagree, the Lead Product Manager **reports the conflict** rather than
resolving it silently or repeating either side as settled product fact. That is
what makes documentation safe to hand to the role that is authoritative about
intent: it arrives as an answer to *what exists*, never to *what is wanted*.

**This reverses half of an earlier trade, openly.** Until 2026-08-18 the Lead Product
Manager saw the specifications and the tracker and nothing else, narrowed on
2026-08-16 after a stale sentence in `README.md` reached the operator as a
statement about the product. What that bought is real and is kept: description
does not arrive labeled as intent, and it never will again while the section
carries its label. What it cost was underestimated. On 2026-08-18 the Lead Product
Manager did not know `bin/yoyo-status` or `yoyo cost` existed until the operator
described them, drafted a work item that mis-assumed which surfaces existed, and
could not evaluate a formatting question about two real outputs it had never
seen — three failures in one day of the operator's routine interface needing the
operator to stand in as its eyes.

What is still given up is also real. Reading all of `docs/` is what let the
Lead Product Manager notice a contradiction between documentation and reality, and
what it reads now is narrower than that: the design document and the decision
records are not there, because they say how the product is built and are the
half of `docs/` that made description reachable as intent in the first place.
Reconciling accumulated documentation against the code belongs to a role that
reads the code, and the harness still does not have one. What it has since
gained is narrower: a management role can [read one named path at a recorded
commit](../guides/configuration/agents.md#reading-the-repository-from-a-conversation), which lets the Lead Product
Manager check a document before it advises about it rather than sweep the tree
for contradictions. Point `specifications` at a wider directory if you would
rather have the breadth than the authority; the confinement rule is the only
limit on where it points.

The documentation is read **after** the specifications have taken what they need
of the context budget, so a repository too large for both keeps the half that is
authoritative and the section names what did not fit. A repository that holds
none of the documentation it named is told so rather than getting a section that
quietly carries less than it says it does — and a project that named none is
told *that*, in different words, because a setting nobody wrote and a document
nobody wrote are two different things to go and do something about.
### Where the code is

**`product.code_folders`** lists the repository paths, each a folder or a file,
whose tracked files count as code when the harness says which code no part
description covers (`yoyo document uncovered`):

```yaml
product:
  id: example
  repository: .
  code_folders:
    - cmd
    - internal
```

Left out, every tracked file outside the document homes counts as code. Each
entry has to be a path inside the repository, written relative to its root. The
setting is read each time the question is asked, so a change needs no restart.
### documents.upkeep_weekly_budget

**`documents.upkeep_weekly_budget`** is the most, in dollars, the harness
spends on keeping documents true of the code in one week: the quick check after
each landing, the scheduled document pass and the revisions it writes, and
`yoyo document update`, together, by provider reported cost ([the scheduled document pass and the weekly budget](../artifacts.md#the-scheduled-document-pass-and-the-weekly-budget)):

```yaml
documents:
  upkeep_weekly_budget: 25
```

Left out, it is a tenth of the previous week's known provider spend, and no
limit in a project's first recorded week. Zero spends nothing on upkeep; a
negative figure is refused. The week runs Monday to Sunday in Pacific time, as
the weekly cost figures count it. Once it is spent, no quick check, scheduled
pass or revision spends until the next week begins, and `yoyo status` says so. The setting
is read each time a check or pass starts, so a change needs no restart of the
harness once it runs a build that knows the key.
## Artifact identity and metadata

The canonical documents upstream of a work item — the brief, the goals, the
designs and specifications, and the decision records — each carry a stable
identity in frontmatter, so something downstream can refer to one durably and
the relationship can be checked rather than believed. They live in three
configured homes:

```yaml
product:
  id: example
  repository: .
  specifications: docs/product     # the brief and the goals: the defaults, so
  designs: docs/designs            # nothing to write down if you use them
  decisions: docs/decisions
```

Each home is walked to any depth, and every `.md` file inside one is an
artifact. Two names are not: a `README.md`, which is a directory index rather
than intent anything refers to, and everything inside the invariants directory,
which sits inside the decisions home by default and carries
[its own identity scheme](../guides/configuration/goals.md#architectural-invariants). A home that does not exist
is not an error — a project that has not written its designs down yet records no
design artifacts.

That exemption is what makes the `README.md` the place these directories explain
themselves in, and `yoyo init` writes one for every home above — the
specifications directory, the `goals` directory under it, the designs, the
decision records, and the invariants. Each states three things and nothing else:
what is filed there, which agent owns it, and whether you may edit one of those
documents by hand. None of that is policy the file invents. A role that is not
the owner proposes an amendment and waits, per the [ownership table](#who-may-change-an-artifact); your
own edit is never refused, and what it is is reported — a revision recorded under
a role that does not own the document is an unauthorized revision every load
names, and what a change leaves stale downstream is
[`yoyo stale`](../guides/configuration/goals.md#traceability-references-and-orphans)'s to report. An index that is
already there is left alone, `--force` included, because it is the project's own
prose rather than something `init` generated; `yoyo doctor` reports one that is
missing or has stopped stating the three things, and `yoyo setup` offers to write
it — asking separately, and defaulting to no, before it replaces one somebody
wrote.

The metadata is the model the invariants already use, deliberately rather than a
second scheme beside it: **the file name is the id**, a frontmatter id that
disagrees with it is refused, the status is stated rather than inferred, and
every write records who changed it and why. The header keeps the latest revision
that said something, the latest amendment where that is another one, the latest
approval, and how many revisions since that approval moved what you approved.
Every earlier revision and approval is in the file's Git history, because each
landing that recorded a revision changed those lines, so `git log -p` on the file
shows them all with their reasons.

```markdown
---
id: v1-goals
kind: goals
title: V1 goals
supports:
    - brief
parent: brief
status: active
revision: 0
changed:
    action: created
    by: product-manager
    at: 2026-08-17T00:00:00Z
    reason: identity added with the artifact metadata schema
---

# V1 goals

Part of: brief

The document itself. The `Part of` line under the title is the harness's,
written from `parent` on every write; everything else below the header is the
owner's.
```

| Field | Meaning |
| --- | --- |
| `id` | The stable identity, and the file's own name: `v1-goals` lives in `v1-goals.md`. Lower-case letters, digits, and hyphens. |
| `kind` | `brief`, `goals`, `non-goals`, `rules`, `design`, `specification`, `decision`, `part`, or `guide`. A `rules` document records the standing rules the operator gave as directives, so every role reads them as product intent. A `part` is a part description, filed in `docs/parts` ([part descriptions](../artifacts.md#part-descriptions)). A `guide` is written for a person using or running the product, filed in `docs/guides`. |
| `title` | One line naming what the document is. |
| `supports` | The artifacts upstream of this one, by id: the goal a design serves, the brief a goal serves. Optional — the brief is the root and supports nothing. |
| `built` | How much of what it describes the code does: `proposed`, `partly built`, or `built`, and no other value. Carried by designs, specifications, decisions, part descriptions and guides, and refused on any other kind. A revision that leaves it out keeps it. A document of those kinds without it is listed by `yoyo document due` as needs review, "built not stated". |
| `parent` | The id of the one existing document this one sits under. A revision that leaves it out keeps it. On every write the harness puts a line under the title, `Part of:` followed by the chain of parent ids from the top, and replaces any line already there. |
| `status` | `draft` (written, not yet active), `active` (what the product currently intends), `superseded` (replaced by a later artifact), or `retired` (stopped applying, not replaced). |
| `revision` | The number of the latest revision, counting from zero. Revision numbers are never reused, so an approval names one for good. |
| `changed` | The latest revision that said something: what changed (`created`, `amended`, `superseded`, `retired`), the role it was recorded under, when, and why. A revision that only gives a goals document's goals their identifiers raises `revision` and leaves `changed` as it was. The role must be the one that [owns the kind](#who-may-change-an-artifact). A creation or an amendment may also say what it did to the product's intent — `intent: consistent` or `intent: fundamental` — which on a document of the product's intent decides [whether it is approved without you](#approving-a-document). |
| `amended` | Written only where the latest amendment, supersession or retirement is not the revision `changed` names: that revision, with who, when, why and the intent. [`yoyo stale`](../artifacts.md#what-a-change-upstream-leaves-stale) reads it, so a later revision never hides an amendment upstream. |
| `approved` | Optional: the latest [approval of the document](#approving-a-document), naming the revision it was given for. |
| `since` | Written beside `approved`: how many revisions after the approved one changed what the document says without being delegated to the Lead Product Manager. The harness counts it as it records each revision, and the approval state reads it. |

A header written before this form lists every revision under `revisions` and
every approval under `approvals`. It still reads, and the next write of the
document replaces it with the form above. A header carrying both forms, or a
`revision` with no `changed`, is refused.

Everything below the frontmatter is the document, and nothing about it is
prescribed here: a brief, a goals document, and a decision record have nothing in
common structurally. The one exception is a part description, which has six
sections and a size limit ([part descriptions](../artifacts.md#part-descriptions)). A specification's own prose contract is the
[introduction-then-goals shape](#product-specifications), which is checked
separately.

Status and revisions have to agree, the same way an invariant's retirement does.
A `superseded` or `retired` artifact must record the revision that ended it, and
one that still applies cannot record one — an artifact whose status says it
was replaced while nothing says when or why records no decision at all. Which
artifact superseded it is not part of the schema yet; the revision's reason says
so in prose.

A file in an artifact home that cannot be read as an artifact is **refused and
named**, which is how an invariant that cannot be read is handled and the
opposite of how a malformed specification is: a document with no usable identity
cannot be referred to, and admitting it under a guessed id would be worse than
saying it is not there. That covers a file with no frontmatter, an unknown or
mistyped field, a status or kind the harness does not know, a missing revision
log, and an id that disagrees with the file name. Two files claiming one id
refuse **both** — choosing between them would hand whatever refers to that id a
document nobody decided on — and each refusal names the other file.

```sh
yoyo artifact list                  # the recorded artifacts; what is not one goes to stderr
yoyo artifact list --kind decision  # one kind
yoyo artifact show v1-goals         # one artifact, its revisions, and your approvals
```

There is no `yoyo artifact create` or `amend`, unlike the invariant commands: an
artifact's content is written by the role that owns it — by hand, or from its
conversation as a typed write, which the harness files with the frontmatter
generated and confirms as the document's approval policy says ([writing a document from a
conversation](../artifacts.md#writing-a-document-from-a-conversation)). What the harness owns is refusing a
document whose identity is missing, malformed, or claimed by something else,
[reporting a change recorded by a role that does not own it](#who-may-change-an-artifact),
and [recording your approval](#approving-a-document).

### Approving a document

Approving the brief and the goals is the one thing the design asks of you
routinely, and until it is written down it lives only in the conversation where
you said it — which leaves an approved goal and a draft one indistinguishable to
everything downstream. `yoyo artifact approve` records it in the document:

```sh
yoyo artifact approve brief --reason "approved in conversation on 2026-08-17"
yoyo artifact approve v1-goals --reason "approved with the adoption goal added"
```

```yaml
approved:
    revision: 1
    by: operator
    at: 2026-08-18T09:00:00Z
    reason: approved in conversation, with the adoption goal added
```

A document written from a conversation whose policy is automatic records
`by: harness` and `policy: approvals.designs` (or the applicable brief or goals
policy). That confirmation opens an isolated run for the exact saved document,
with configured checks and independent review before normal integration;
it does not leave a file for you to commit. It needs `approvals.integration:
automatic` as well; where integration is `human`, the document is put to you to
confirm instead. A document governed by `approvals.brief` or `approvals.goals`
— the non-goals, the operating rules, and anything filed in the specifications
directory included — is never confirmed by the harness, whatever those settings
say: it is approved by the Lead Product Manager where she records the creation
or revision as consistent with intent with its directing work item, and is yours
to approve otherwise, as below — a new goals document or brief, and a revision
of either that adds or removes a goal or was not approved as it stood before it, among them however it is marked. [Writing a document from a conversation](../artifacts.md#writing-a-document-from-a-conversation)
describes restart recovery and failures returned to the owner.

`at` is when the approval was **recorded**, which is not always when it was given
— an approval given in conversation is written down afterwards — so say when and
how you gave it in `--reason`, which is the half only you can attest to.

**The approval lands through a reviewed run, and the command says so.** The
run changes only that document, adding your approval to its frontmatter; it
runs the document's checks and an independent review, and lands through the
protected merge, or, where `approvals.integration` is not `automatic`, is left
on its branch for you to merge as every change there is. Nothing is written into
your checkout and nothing is yours to commit. The command names the run and
prints what it came to, and `--json` carries the two as `publishing` and
`published`. A run that stops without landing the approval says why, and the
approval is given again once that is answered. The only ways into the target
branch are a reviewed promotion and your own hand, which is why the approval
takes the first of them rather than a commit the harness makes.

**Where no run can carry it, the write lands in your checkout and stops
there, and the command says so.** That is a project with no independent reviewer
configured. A project that keeps its intent in a companion intent repository
lands the approval through a run cut from that repository instead:

```
docs/product/brief.md is now an uncommitted change in /home/you/src/example, and
a run against that checkout refuses to start while it is; committing it is
yours, under your own identity
```

**The checkout is named rather than assumed**, because which one the write landed
in is this configuration's answer: `--config` naming another project, a
`YOYODYNE_CONFIG` in your environment, and a linked worktree carrying its own
`.yoyodyne` each point `approve` at a different repository, and the run that
refuses to start is a run over the one that was written to. `--json` carries the
same sentence as `pending_commit`. A refused approval writes nothing, so it says
nothing.

**The approval is yours, and a process an agent started cannot record one.** A
goal you approved is what lets work be admitted without asking you, so a run
that could approve the goals could admit whatever it liked against them. Every
process the harness launches for a role carries `YOYODYNE_AGENT_ROLE`, and
`approve` refuses a process that carries it before it opens the store —
`yoyo artifact approve is refused from a process the harness launched for the
developer: a person approves an artifact, and an agent's process is not one` —
as [`yoyo pause`, `yoyo resume`, and `yoyo release`](../operations.md#pausing-everything-and-resuming-it)
do. Behind that, the write it would have made is to a protected path, which the
harness refuses in a run's change whatever ran the command — tested end to end
by a developer run whose change carries a forged approval in
`docs/product/goals`, refused with nothing reaching the target branch.

**The approval names the revision it was given for**, by the number the
header's `revision` line counts. Numbers are never reused, so it means one change
forever, and the arithmetic that follows is the point: an approval of the latest
revision is a document approved as it stands, and an approval of an earlier one
is a document that has been amended since you saw it. The header's `since` line
says how many revisions since the approval count against it, worked out as each
was recorded, so it says the same whether or not the header still holds them.
A revision that only gives
a goals document's goals identifiers — the bracketed name an entry opens with —
is not counted: it is recorded as `identified` rather than `amended`, changes no
goal's words, and leaves the document approved as it stands. You can still
approve such a document, or one the Lead Product Manager has reworded since: the
approval is then recorded against the revision as it now stands, and replaces
the earlier approval in the header; the earlier one stays in the file's Git
history. Only a revision that already carries
an approval is refused. `yoyo artifact list` and `show` say which:

```
v1-goals [goals, active] V1 goals
  file: docs/product/goals/v1-goals.md
  supports: brief
  approval: approved and amended since — given by the operator 2026-08-18T09:00:00Z,
            for revision 1, and one revision was recorded after it, so the document
            as it now reads is not what was approved
```

**A change to the product's intent that is consistent with what you approved
is not one you are asked about.** The test is what the goals admit: a change is
of fundamental intent if the goals would afterwards admit work they refused
before, or refuse work they admitted, and that is yours; anything else is a
consistent rewording, or the recording of intent you already gave, delegated to
the Lead Product Manager. That holds for every document filed in the
specifications directory — the brief, the goals, the non-goals, the operating
rules — and for a creation as much as a revision. Which one a change is, is the
Lead Product Manager's judgement, and it is recorded on the revision rather than
inferred from it:

```yaml
changed:
    action: amended
    by: product-manager
    at: 2026-09-26T20:00:00Z
    reason: yoyodyne-ifd.437.11 - the autonomy goal names the Lead Product Manager
    intent: consistent
```

A creation or an amendment of a document of the product's intent recorded by
the Lead Product Manager as `intent: consistent`, with a reason that opens with
the work item that directed it, leaves the document approved: work naming its
goals is admitted exactly as before, `yoyo artifact show` says the approval
stands through that many rewordings, and
[`yoyo stale`](../artifacts.md#what-a-change-upstream-leaves-stale) lists it as a
rewording rather than an amendment. One she writes from her conversation is
recorded as approved by her, not by you and not by a setting:

```yaml
approved:
    revision: 0
    by: product-manager
    at: 2026-10-20T19:00:00Z
    reason: yoyodyne-ifd.433.17 - approved by the Lead Product Manager, who recorded this creation as consistent with intent; ...
```

The approval names her and opens with the directing item, and it is refused
when the file is read if the revision it names is not one she recorded that
way. So a document that records rules you already gave is created approved
rather than put to you. Every other change is still yours, whatever
`approvals.brief` and `approvals.goals` say — one recorded as
`intent: fundamental`, one that says nothing, and one labelled consistent whose
record is short of the rest: recorded by another role, against a document that
is not the product's intent, or with no item named. The last of
those is said on `show` with what it is missing, so the label does not read as
ignored. What is checked is the shape of the identifier the reason opens with and
not that the tracker holds it; the reason is the record you follow to the
decision. An identifier with a digit in it, such as `yoyodyne-ifd.437.11`, counts
however the reason goes on. One with none, such as `yoyodyne-utbi`, counts where
its second part is three to eight lower-case letters and it is followed by a
colon, a spaced dash, or a closing bracket, so that a reason opening with an
ordinary hyphenated word, such as "re-worded for clarity", names no item.

Two changes are yours however they are marked, because they always change what
the goals admit: creating a goals document or the brief, and a revision of
either that adds or removes a statement under its `Goals` heading. A creation
carrying the mark says so on `list` and `show`. A revision is compared with the
document it replaces, matching goals by identifier, then by wording, then by
place, so a goal reworded where it stands is still the Lead Product Manager's;
one added or removed is put to you, and she is told which statement it was. The
independent reviewer of the run that lands any change she marked consistent is
told to test the mark against what the goals admit and refuse, and to refuse the
change where it is wrong, because that review is the only other check on her
claim.

**Your `approvals` configuration decides what is asked of you.** `approvals.brief`
and `approvals.goals` are `human` by default and `approvals.designs` is
`automatic`, deliberately rather than by inheritance: the brief and the goals are
what you state and what everything else traces back to, while a design serving an
approved goal is the architect's judgement about how, and approving each one is
the per-change gate autonomy is the absence of. Approving the goals is the one
approval that then carries weight elsewhere, because it is what work is admitted
against. `approvals.goals` covers the
non-goals with the goals, because a bound on intent nobody approved is as much
unapproved intent as a goal is; it covers the operating rules for the same
reason, and it covers every other document filed in the specifications
directory too, whatever its kind, because everything there is
authoritative product intent. A decision record is the architect's account of
how something was decided rather than a statement of what the product should do,
so `approvals.designs` governs it as it governs a design.

Setting `approvals.brief` or `approvals.goals` to `automatic` does not hand a
document of the product's intent to the harness to confirm. Such a document is
approved by you, or by the Lead Product Manager for a change she records as
consistent with intent as above, whatever the setting says, and `yoyo artifact
list` and `show` say it is yours to approve while it waits on you, naming the
setting they set aside.

**Recording an approval gates one thing: what reaches the work queue.** An
unapproved document still loads, still governs what is downstream of it, and
stops nothing that reads it. What your approval of the goals decides is whether
work serving them is admitted without asking you — see
[what reaches the queue](../guides/configuration/goals.md#what-reaches-the-queue). Everywhere else, an
amendment after approval changes what is reported about the document rather than
what is allowed, and what `human` buys you is that the difference is visible — in
the document, in the listings, and in `--json`, where each artifact's `state` is
`approved`, `amended`, or `unapproved`.

### Who may change an artifact

Ownership is an authorization boundary rather than a prompt convention, so it is
in code the way the invariants' is, rather than in a persona a configuration can
weaken.

| Kind | Owner | Every other role |
| --- | --- | --- |
| `brief`, `goals`, `non-goals`, `rules` | Lead Product Manager | Asks questions and [proposes amendments](#proposing-a-change-to-a-document-you-do-not-own) |
| `design`, `specification`, `decision`, `part` | Architect | Identifies risks, asks questions, and [proposes amendments](#proposing-a-change-to-a-document-you-do-not-own); a developer whose change makes a part description untrue corrects it in that change, all but its rules ([part descriptions](../artifacts.md#part-descriptions)) |

The development manager appears in neither row, because it owns no repository
document: its decomposition is Beads work rather than Markdown. Nothing here
constrains **you**. The boundary is between agent roles, and the operator directs
any of them.

It holds in two places, and both are live.

**Writing.** The package that writes an artifact refuses a role that does not own
the kind, on creating, amending, superseding, and retiring one, and records the
role that did in the revision log. That is the path a document written from a
conversation takes: the owning role emits a typed action, and the harness
performs the write through this boundary under that role's authority. A document
of a kind whose approval policy is automatic — a design, a specification, or a
decision record under `approvals.designs: automatic` — is confirmed without
asking you, records the harness and the policy as what confirmed it, and merges
through a reviewed run with its own checks and an independent review. A
document of the product's intent that the Lead Product Manager records as
`intent: consistent` is approved by her the same way, save a new goals document
or brief, a revision of either that adds or removes a goal, and a revision of
either that was not approved as it stood before it, which wait for you however
they are marked. A new or revised document of any other kind, and a
change of the product's intent, still waits for your confirmation, and once you give it lands through the same reviewed run; nothing
is left in your checkout for you to commit — see [writing a document from a
conversation](../artifacts.md#writing-a-document-from-a-conversation). A role that
names a kind it does not own, or a home its kind is not filed in, is refused
before anything is confirmed and before you are asked about it. There is still no `yoyo artifact create`: a
command would need the document's prose typed at a shell, which is the
transcription the typed action exists to end.

**Reading.** A document whose header records a change by a role that does
not own it is **reported every time the artifacts are loaded**, as an
`unauthorized-revision` beside the [broken relationships](../guides/configuration/goals.md#traceability-references-and-orphans),
naming the file and which entries crossed: the `changed` line of a short header,
or every entry of a header in the older long form. It is the half that catches a
hand-edited header, wherever it came from.

It reports rather than refuses, deliberately. Refusing would drop the document
out of the set, report everything that referred to it as naming something nobody
wrote, and leave a file that could neither load nor be corrected. So the
document keeps loading, keeps governing, and stays amendable by its owner. The
report stands until the owner's next write, which records the owner on the
`changed` line; the crossing itself stays in the file's Git history.

**A third place, and the one that catches an editor.** Both halves above are
about the document — who wrote it, and what its log says. Neither notices a
developer that simply opens the file. That is what the protected-path gate below
is for, and it is why an agent with an editor in its worktree is no longer the
open case it was: the edit is refused before anybody reviews it, whatever the
revision log does or does not say about it.

### Protected paths in a developer's change

The documents above are upstream of every change a developer makes. A developer
that edits one is redefining what its own work is measured against, and reading
the diff does not tell that from a legitimate edit — both are a file that
changed. So these paths are **default-deny for a developer's diff**:

| Protected | Setting it follows |
| --- | --- |
| `.yoyodyne/` | fixed; the configuration directory |
| `docs/product/` | `product.specifications` |
| `docs/designs/` | `product.designs` |
| `docs/decisions/` | `product.decisions` |
| `docs/decisions/invariants/` | `product.invariants` |

The set follows your configuration rather than the default layout: a project
that keeps its designs elsewhere has not thereby made them a developer's to
rewrite.

**The tracker's export is refused the same way.** A worktree is given your
checkout's own `.beads/issues.jsonl` and that copy is
[held out of the run's change](../guides/work/running-an-item.md) with Git's skip-worktree bit — which
lives in the worktree's index under `.git`, a directory the developer's sandbox
grants writes to. One `git update-index --no-skip-worktree` inside the run would
turn the refreshed export into a modification the harness commits, promotes, and
conflicts every other run against, so the export joins this gate: a diff
containing it is refused, and the refusal names what the file is and how it got
there rather than only the path. The paths refused are the exports the harness
refreshes, so the two never drift apart.

**How it behaves.** The gate runs in front of the deterministic checks, on every
attempt, over every path the change touches — tracked, untracked, and both sides
of a move. A change that touches one of these paths without a grant is refused
and handed back to the same developer inside the same repair loop a failing check
uses, spending from the same budget, and the refusal names how a grant is made.
Where the product [reports to Slack](../guides/slack/slack-setup.md), each refusal handed back
is also said in the item's thread, in the developer's voice, naming the refused
paths, what the item grants, and the grant line that would admit them — so a
repair round spent on it is a round with a stated reason rather than one only
the item's notes explain. A refusal that finds the budget already spent buys no
round, and the blocker line that ends the run is what names its paths.
No reviewer is asked about it: the class of finding this replaces used to cost an
Opus review cycle to reach, and it costs a string comparison here. A run whose
repair budget is spent still refusing is blocked on the work item, with the
refused paths and the item's grants both named, because which of the two is wrong
is a person's decision.

**Granting a path.** An exception is declared in the work item's text, on a line
beginning with the marker:

```text
Protected-path grant: docs/designs/v1-harness-design.md
```

Several paths on one line are separated by commas or spaces, and several such
lines are read together. A grant naming a file admits that file alone; a grant
naming a directory admits what is inside it. A grant of the repository root is
not a grant, and prose that merely discusses these paths grants nothing — the
marker has to begin the line, which is why it is an unlovely token rather than a
phrase an item could produce by accident.

**Which fields count, and why it is not "whoever wrote it".** A grant is read
from the item's **title, description, design guidance, and acceptance criteria**,
and **not from its notes**. The gate does not ask who typed a grant — it cannot,
because the tracker records no authorship the harness could check. What it relies
on instead is *when*: those four fields exist before the run starts and no part of
the harness writes to them, so a grant in one of them predates the change it
admits. The notes are the opposite — the harness appends each run's own record
there, including the reviewer's summary and findings — so a grant read from the
notes could be an agent's own prose, admitted to the next run of the same item.
That is the case this gate exists to stop, so the notes do not count.

The practical consequence: **a grant written into the notes silently does not
count.** A run refused despite an item that plainly names the path is usually
this. Both the refusal and the blocker name the fields a grant is read from.

**The paths a grant does not reach.** A grant is an exception to *this harness's*
default-deny, and to nothing else's — and one directory of this harness's own
is beyond it too, below. Claude Code refuses an agent's writes to its own
settings files above anything yoyodyne permits — the editing tools are denied
there however the run is configured, and the shell sandbox names the file and
cannot be disabled by policy — so an item that grants one of them has admitted
work no run can do, and the run discovers that by spending its repair budget
against it. One item spent three rounds there before this was recorded anywhere.

| Beyond any grant | Refused by |
| --- | --- |
| `.claude/settings.json` | Claude Code |
| `.claude/settings.local.json` | Claude Code |
| `.yoyodyne/roles/` | Yoyodyne, absolutely |

So the harness refuses a creation, an update, or a proposal whose text grants one
of these, and the refusal names who refuses it: what is wrong is not the item's
judgement about the path, but that the change is a person's to make by hand
rather than a run's to be given. Only the marker is refused — prose that names
one of these files grants nothing and admits fine, which is what lets an item
*about* this boundary exist at all.

**The role definitions are refused by this harness itself, and for a reason of
its own.** A role definition says what a role may do, so a run that could write
one could widen its own authority — the one thing
`configuration-never-grants-authority` forbids. The rest of `.yoyodyne/` is
default-deny with the item as the way out; this directory has no way out at
all, decided change or not
([configurable workflows](../designs/configurable-workflows.md#the-authority-model)).
A grant naming `.yoyodyne/roles` or anything inside it is refused at the same
three doors and by the run before it claims the item, and a change touching the
directory is refused by the diff gate **whatever the item grants** — a grant of
`.yoyodyne`, which is still how an item admits the rest of the configuration,
does not reach inside it. The comparison folds case, because on a
case-insensitive filesystem `.yoyodyne/Roles/` is the same directory. A person
changes a role definition by hand, and the operator's activation is what makes
it effective.

**The `intake` section of the configuration is beyond a grant too, though the
file around it is not.** It says where the harness reads messages from, which
rules decide what they start, and who is asked about them, and it is the
operator's alone ([scheduled message intake](../designs/scheduled-message-intake.md),
section 1). A grant of `.yoyodyne/config.yaml` or of `.yoyodyne` still lets a run
change the file's other settings. Wherever the change touches that file (or the
older `.yoyodyne.yaml`), the harness reads the `intake` section from the copy at
the run's base commit and from the copy in the change, as configuration rather
than as lines of text, and refuses the change where the two differ, before any
check runs and before a reviewer sees it. So reformatting or reordering the file
is not refused, and an `intake: {}` is the same as no section. The refusal names
the file and what changed in the section, down to the query, such as
`intake.queries.slack-bugs`, and says no grant settles it. It goes back to the
developer in the same repair loop as any other refused path. A copy that cannot
be read as configuration, or that is a link rather than an ordinary file, is
refused too, because its section cannot be shown to be unchanged. The operator
changes `intake` by editing the file himself.

**And once more, where all four fields are read.** Those three doors carry an
item's title and description; a grant is honoured from its design guidance and
acceptance criteria too, and nothing in the harness writes either of those — they
reach an item through the tracker's own command. So the run asks the same
question itself, over all four fields, before the item is claimed: a run that
would start on such an item refuses to start, which is the same refusal one step
later and still before a single repair round is spent. That is also what covers
an item admitted before this gate existed. The developer contract names the same
paths for the case no gate can catch — an item that describes the work without
granting anything, whose developer would otherwise spend attempts looking for a
way in.

The provider rows are short and evidenced rather than a guess at everything a
provider's sandbox refuses: an entry refuses work at admission, so a path added on
suspicion costs items nobody needed to refuse. They grow the same way they started —
something meets the wall and reports it. The role-definitions row is not one of
them: it is this harness's own refusal, decided in the design rather than met by a
run, and it is absolute by that decision.

**A done-condition is never written against one of these homes.** The gate
above refuses a diff; what it cannot refuse is an item whose *done-condition*
lives in a document the run may not write — "the design's query list marks the
query as existing", "reconcile the design document's `yoyo status` entry", "her
ruling is recorded on the design". Such a condition is one no diff can meet, and
a run handed it lands what it can and parks on the rest. Three items did that in
one week (`yoyodyne-ifd.141.1`, `.63`, and `.68.25` before them), each caught by
the reviewer after the run had spent itself, each fixed afterwards by the
architect amending the document through the governed path. So the check is made
where the item is written: a creation, an update that rewrites the description,
or a proposal whose "Done means" clauses or acceptance criteria name a document
the product, designs, decisions, or invariants homes own — by the path of a file
in one of them, or by its name as below — is refused unless the item grants that path,
with the clause quoted and both fixes named: take the clause out and say the
document's owner amends it through the governed path once the run's summary
names what there is to record, or, where the change behind it is already
decided, carry the grant. Only the done-conditions are read — the whole of the
acceptance criteria, and in the description the sentences from a "Done means"
(or "Done:", "done when") to the end of their paragraph — because an item cites
these documents in nearly every description, as the design it builds against or
the ruling it obeys, and a citation is not a condition. A document is named by
its path, or by a phrase whose subject is the document itself: its id, however
the prose joins the words, with the noun `design`, `document`, `decision`, or
`record` beside it ("the machine-home design", "the program manager's design"),
or an id that ends in such a word, or in `goals` or `rules`, on its own ("the
slack-reporting design" names `docs/designs/slack-reporting-design.md`, and
"the v1 goals" names `docs/product/goals/v1-goals.md`). A plural or a verb
after an id is not the document: "the program manager records its lane report"
is the role acting. A design's name used as ordinary
words inside a phrase about something else is not the design: "the machine-home
project directory" is a folder, "no program manager is configured" is the role,
and a file of the design's name written without the home's path is a file
somewhere else. A path names a document only where it names a file in a home: a
home's own path, or a folder inside one, is mentioned as often as a rule about
where changes land as a place the run writes, and is not refused. A one-word id
such as `brief` is left to the path, and an invariant is named by its path only.
A done-condition saying a design is
recorded, published, or ratified is still refused on an item naming no
executor, whichever document it names. The run asks the same
question of the item it is handed, over the acceptance criteria as well, before
it claims the item, and refuses to start rather than parking on the condition
afterwards — which is what covers an item whose criteria were written with the
tracker's own command, and an item admitted before this existed. Neither check
reaches `.claude/settings.json`, `.claude/settings.local.json`, or
`.yoyodyne/roles/`, which stay beyond any grant as above. [How work flows](../guides/work/running-an-item.md#what-an-item-may-ask-of-a-run)
states the rule from the item's side.

**The configuration directory is read the same way, by path alone.** A
done-condition that names a file under `.yoyodyne/` — `.yoyodyne/config.yaml`
— is refused unless the item carries a `Protected-path grant:` line covering it
(the file, or a directory around it), because a run's edit there is refused and
reverted and every repair attempt goes on it. The fixes are the grant, where the
change is already decided, or an executor naming the conversation of the role
whose work the change is, which keeps the item from ever being selected for a run.
Naming the directory itself or a folder inside it names no file and is not read,
and the role definitions under `.yoyodyne/roles/` stay beyond every grant: they
are refused exactly as before.

**What a grant does not do.** It admits the path; it does not decide what is
written into it. The legitimate use of the exception is recording a change
somebody already decided — an approved amendment, an operator's decision — never
delegating the deciding, so a grant should name that decision, and the reviewer
is instructed to look for it: a granted path whose item names no decided change
behind the grant is a finding at major severity or higher. The gate is a string
comparison and cannot ask this question; the reviewer can, which is why the two
halves sit where they do. A branch review is not asked it at all, because it
reads commits rather than the items their grants live in.

Nothing any agent produces during a run grants a path. A developer that
genuinely needs one says so in its summary and
[proposes the change](#proposing-a-change-to-a-document-you-do-not-own); the
grant goes into the item, which is not a developer's to write. Which role
maintains an item's text is a question about the fixed set of roles rather than
about this gate, and this document does not answer it.

### Proposing a change to a document you do not own

A role that may not edit a document and has no way to say it is wrong has two
moves left, and both are bad: build against intent it believes is wrong, or edit
the document anyway. So there is a third: one block, in the contract, carried by
every role that has it. Today that is the developer, which is the role that meets
the boundary while implementing against a document — a developer that finds the
design contradicts the goal it serves ends its reply with it:

````text
```yoyodyne-amendment
{"proposals":[{"artifact":"v1-design","change":"say which of the two orderings holds","why":"the work item cannot be implemented against both"}]}
```
````

The harness resolves the document to its kind and its kind to its owner, so who
is being asked follows from the document rather than from anything the agent
claims. A proposal naming a document nobody records is refused, because there is
no owner to decide a change to a document that does not exist, and a proposal
from the role that already owns the document is refused too: that role amends
it. **The refusal reaches you, and it reaches the agent that wrote it on that
agent's next invocation in the same run, if there is one.** It is named on the
run's outcome beside the proposals that were kept, and it is carried on the run's
own state, tagged with the role that proposed it, so that role's next invocation
on the run — a repair attempt, a continuation triage granted, the re-ask an
interim reply earns — opens with it in the harness's own words: nothing was
recorded, nobody was asked, do not describe the proposal as raised, take the
claim back out of anything already written, and propose it again if it is still
worth proposing. That role's next reply spends it, so an agent is told once, and
a refusal is only ever shown to the role that earned it. Since the developer is
the only role carrying the block today, the developer is the only role that earns
one.

The condition is the whole of it, and it is worth reading plainly: **a
developer invoked once, whose only reply carried the refused block, is never
told.** The harness cannot read a proposal before the reply that carries it, and
a run whose one attempt succeeds asks that developer nothing afterwards, so the
refusal is on the run for you alone. What covers that case is the contract rather
than the carry-back — every developer is told in advance that writing the block
is not the proposal being recorded, that the harness can only answer afterwards,
and that nothing it writes may therefore assert a proposal has been raised. The
carry-back is what repairs a claim the contract did not stop; the contract is
what stops it where nothing can carry anything back. The artifact ids are what
`yoyo artifact list` prints.

**Nothing an unapproved proposal contains reaches the document, and neither does
anything an approved one contains.** A proposal carries what should become true
and why, never replacement prose — the size bound on it is what keeps it an
argument rather than an edit waiting to be pasted. Approving records that the
owner's authority came down in favour of the change; the change itself is then
made by the owner, in the document, in a revision recorded under that role.

Like a report, a proposal costs its run nothing: the run integrates exactly as it
would have, and a proposal the harness cannot read or cannot keep is named on the
outcome rather than failing the attempt it arrived with. It is durable in the
same place and for the same reason — the run that argued the design was wrong is
finished and cleaned up long before anybody decides what to do about it.

**What could not be kept is durable too**, on the run's record rather than only
on the outcome `yoyo run` prints. Every proposal the harness could not read or
record, and every report it could not read or collect, is written onto the run's
state in the harness's own words — `amendment_problem` and `report_problem`, the
same two fields the outcome carries — and `yoyo status <beads-id>` prints each
under the run as `proposal not kept:` and `report not kept:`. They were for a
long time on the outcome alone, which is printed once by the process that made
it and gone with it, so a proposal that was refused, or that was made on a run
whose process died before it reported, read afterwards exactly as one never
made: one run's three lost proposals went unnoticed for four runs on that
account, and could no longer be diagnosed when they were. Nothing spends these
— the carried refusal above is emptied by the developer's next reply, and the
record stays for whoever audits later.

```sh
yoyo amendment list                       # what is waiting to be decided
yoyo amendment list --owner architect     # one owner's queue
yoyo amendment show <id>                  # one proposal and what became of it
yoyo amendment approve <id> --reason ...  # record the change as authorized
yoyo amendment decline <id> --reason ...  # turn it down, keeping why
```

**The role that owns the document decides it.** Proposals against the
designs, the specifications, and the decision records are carried into the
architect's conversation, and proposals against the documents in the product
home into the Lead Product Manager's, and each decides the ones against its own
documents with the `amendment` action in its tracker block — `approve` or
`decline`, with the reason. The harness writes that decision onto the proposal
exactly as `yoyo amendment approve` or `decline` would, under the owner's
authority, with the owner named as the one who decided and the conversation it
decided in; it refuses a decision on a document the role does not own. You are
told afterwards — the decision is said in the thread of the work that raised
the proposal — and are not asked. An owner may write its own documents, which
is how an approved change is made: it writes the revision as a typed action,
confirmation follows the document's policy, and the harness performs the write
— see [writing a document from a
conversation](../artifacts.md#writing-a-document-from-a-conversation).

**What stays yours is a change of fundamental intent.** A proposal against the
brief or the goals is the operator's to decide unless it says
it is consistent with what they intend — the proposer marks it with `"intent":
"consistent"` or `"fundamental"`, and one that says nothing stays yours, because
the default is the operator's and it takes a recorded claim to move off it. The
Lead Product Manager is refused a decision on one of those and argues it for you
instead. Every proposal says, wherever it is listed, whether its owner or you
decide it. `yoyo amendment` still decides any proposal nobody has decided yet,
which is how you override an owner — the same override path `yoyo invariant`
documents — and the record says you exercised the owner's authority rather
than that the owner answered. A decline keeps the reason it was turned down
with, because a proposal refused silently is one the same argument arrives to
make again.

The argument is made on a cadence as well as when you open the conversation: a
[recurring task](../guides/configuration/agents.md#working-the-amendment-queue-on-a-cadence) wakes the owner
with the undecided proposals, oldest first and bounded. It decides the ones
that are its own, and records what it recommends on the ones you decide —
approve, decline, or merge with another, with the reason — as one batch on the
firing's report, which is sent to you once as one decision list and named on
`yoyo status` until you have decided it.

The reviewer is deliberately not given this block. What it finds wrong with a
change is a finding, which decides whether the change is repaired; a reviewer
that could also propose amendments would have two ways to say one thing. The
Lead Product Manager raises what it cannot place under a goal as a concern, which
stops and asks you, for the same reason.

A developer that could not be talked out of its argument makes it again on every
repair attempt, and the second and later copies within one run are dropped: one
disagreement is one proposal, rather than one per attempt for whoever decides to
answer several times over. Two proposals count as the same argument when they
ask for the same change to the same document; restating the reasoning does not
make a new one, and **neither does rewording what is asked for**. A developer
handed a repair writes its block again rather than copying the one before it, so
one argument arrives spelled two ways, and a comparison that read the wording
literally put both of them in front of whoever decides.

What is compared is the share of content words the two changes have in common,
with the function words dropped — those are what any two English sentences share
whatever they say, so leaving them in narrows the very gap this is reading.
Different documents are never one argument however alike the two read, because
they are decided by different owners. The boundary is measured rather than
picked: on the five proposals one run made about one design, the two pairs the
architect decided as one argument each score 0.47 and 0.97, and the closest pair
the architect decided as two — the same fact asked for in two different sections
— scores 0.28. It sits at 0.4, nearer the duplicates than the midpoint, because
the two errors do not cost the same: a restatement that gets through costs its
owner a second copy of an argument they are already reading, and two arguments
folded into one cost the second of them its decision, silently. Those five
proposals are quoted in the test beside the comparison, so moving the boundary
fails there rather than in an owner's queue.

What it reaches is one run, in whichever process continues it. Every proposal
the run's agents make is written onto the run's own state as `amendments`: each
one raised, with the id it was recorded under, and each one dropped as a
restatement, with the id of the raised proposal it was folded into and the
likeness it was folded on. That record is the memory the next proposal is
compared against, so a run continued in a second process — by a usage-limit
pause that exited on its in-process bound, or by a repair triage re-entering it —
reads it back and folds a restatement made there exactly as the first process
would have. It is also the only record a drop has: a dropped proposal reaches
neither the amendment log nor `amendment_problem`, so a pair the boundary folded
wrongly would otherwise lose its second argument with nothing anybody could
find. `yoyo status <beads-id>` prints each drop under the run as
`restatement dropped:`, naming the document, the proposal it was folded into,
the likeness, and the change as it was written, and `--json` carries the whole
list. The record holds 32 proposals; past that a restatement is raised rather
than dropped, because a drop the record cannot hold is exactly the lost argument
it exists to prevent. Nothing compares a proposal against one an earlier run
raised.

**This is a second proposal path rather than a reuse of the one the conversation
already has**, and that is worth knowing because it was not the first choice. The
Lead Product Manager's work-item proposals live in the conversation that raised them,
in memory, decided inside a turn. A proposed amendment has to survive the run
that raised it, is addressed to an owning role rather than to you alone, and is
decided from the command line days later — so what carries over is the shape
(propose, never defer an edit, decide explicitly, record the decision) rather
than the code. The cost is two vocabularies for one idea: a proposal in the
conversation is a work item, and a proposal in `yoyo amendment` is a change to a
document. Consolidating them is not done.
