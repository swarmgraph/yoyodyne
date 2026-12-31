---
id: artifacts
kind: guide
title: Configuring artifact homes, identity, and ownership
covers:
    - internal/config
    - internal/artifact
    - internal/artifacthome
    - internal/contextbundle
checked_at: 84865505f09c1cabee30b4e368d012acbbc7c3c9
built: built
parent: configuration
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-26T07:54:25.444032Z
    reason: 'Document tree piece 2 (yoyodyne-l6y23): the ownership table said every other role proposes amendments, against the protected-paths guide, which says only the developer carries that block. At main 84865505 only a developer run''s reply is read for proposals (internal/toolcatalog/catalog.go line 52; amendment.Collect is called only from internal/orchestrator/amendments.go), and the program manager''s grant is held before anything uses it (declaredAhead in internal/rolecapability/bundles.go). The table now says what other roles do today, adds the guide and overview kinds the architect owns (internal/artifact/approval.go line 435), and one sentence says where proposals come from. The rest of the section is unchanged.'
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-26T07:54:25.444032Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7224, for document-7224.1 under the automatic approval policy
---
# Configuring artifact homes, identity, and ownership

Part of: overview > configuration

This guide is for an operator setting up or changing, in
`.yoyodyne/config.yaml`, where the product's documents live and who may change
them. It answers where every role reads the product's intent from, which files
count as code, what keeping documents true may spend in a week, what identifies
a document, how an approval is recorded, and who may change which document.
[Protected paths and proposals](protected-paths-and-proposals.md) says which
paths a developer's change is refused from touching, and how a role proposes a
change to a document it does not own.

[The configuration index](../../configuration.md) lists the other configuration guides.

## Product specifications

**Every role reads the specifications directory as authoritative product
intent, and reads all of it.** That is the operator's direction —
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
[`yoyo stale`](goals.md#what-a-change-upstream-leaves-stale), naming both.

A **specification** is one Markdown file that opens with an introduction saying
what the thing is and why it exists, and states the goals that serve it after
that introduction:

```markdown
# Bounded runs

Yoyodyne runs one bounded work item at a time, because a change nobody can
review is not a change anybody can trust.

## Goals

- A run integrates only behind [protected paths](protected-paths-and-proposals.md#protected-paths-in-a-developers-change),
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
does with that signal is the [persona's](agents.md#personas) — the built-in one opens a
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
additionally do is [read one named path at a recorded commit](conversations-and-reach.md#reading-the-repository-from-a-conversation)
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
Yoyodyne's own documentation is a set of generic paths, such as `docs/work.md`,
`docs/guides/reporting/what-the-work-cost.md` and `docs/operations.md`, and a
repository that happens to hold a file at one of them means something else by
it. Handing those to an adopting project's Lead Product Manager labeled "what
the product ships" is a stranger's prose arriving as description of your
product, so the harness does not do it: **that set applies only to Yoyodyne's
own repository**, which it identifies by the Go module that repository
declares, and every other project is shown what it names and nothing else.

**What Yoyodyne itself carries** is the list `HarnessShippedDocumentation` in
`internal/contextbundle/product.go`, and that list, not this guide, is the
record of which files are in it. This guide gives no count and copies no
entries, because the list grows each time a guide is split out of a longer
one. By kind, it holds `README.md`; the overview at `docs/overview.md`, the
top of the document tree, which links down to every document; the operator
guides beside it on the
conversation, on how work flows, on what comes back to you, on setting up,
starting and stopping, and running and recovering the harness; the remaining
single files those guides were split from; and the guides to working on yoyo
itself. It is deliberately narrower than the README's [further-reading
index](../../../README.md#further-reading): the provider-plugin format, the
coined-term register, the Slack setup, the release notes, the setup skill, and
the design are all reachable from there and none of them is carried here. So
adding a document to that index does not thereby show it to the Lead Product
Manager — the set has to name it, and a test holds the set to documents this
repository actually has, because a path that stops resolving is a surface the
Lead Product Manager silently stops being given.

**The set has a ceiling, and a margin under it that warns.** The
documents are carried in full — that is the Lead Product Manager's decision, taken
the first time the limit was raised and kept when the fixed budget was replaced
by this ceiling — and what they add up to is
measured against `ShippedDocumentationCeiling` in the same file, which is set
well above what they are today and marks the point at which the briefing's
token cost is a product question again; the constant's comment says what that
cost is. On every run, whether the suite passed or failed, `make test` prints
after the suite the set's total size, the room left under the ceiling, and the
five largest documents with their sizes — printed there deliberately, since
`go test ./...` discards what a passing test says. Inside
`ShippedDocumentationMargin` of the ceiling it adds a `WARNING:` line, every conversation that
opens says so on stderr, and the briefing itself says so to the role, naming
the room left and the reduction that buys more: cutting from `README.md` and the
configuration index the text the split guides also carry; nothing
fails. Only reaching the ceiling fails the test. The set's size is written down on every pass, whatever
its standing: the briefing states it, the conversation's record keeps it with
the picture it was taken for (`yoyo agent list` prints it beside the picture's
commit), and a refresh records it on the event. Over the three weeks before
the ceiling replaced it, the limit was a budget the set was always within bytes of, raised
four times, and every documentation edit failed that test on a sentence
unrelated to it; a reported margin under a distant ceiling is what replaced
that.

The label is the whole of the arrangement, so it is worth reading twice. The
specifications are the only statement of what the product is for; nothing in the
shipped-surface section revises that, however emphatically it is written. Where
the two disagree, the Lead Product Manager **reports the conflict** rather than
resolving it silently or repeating either side as settled product fact. That is
what makes documentation safe to hand to the role that is authoritative about
intent: it arrives as an answer to *what exists*, never to *what is wanted*.

**This reverses half of an earlier trade, openly.** Before it, the Lead Product
Manager saw the specifications and the tracker and nothing else, narrowed
after a stale sentence in `README.md` reached the operator as a
statement about the product. What that bought is real and is kept: description
does not arrive labeled as intent, and it never will again while the section
carries its label. What it cost was underestimated. In a single day the Lead Product
Manager did not know bin/yoyo-status or `yoyo cost` existed until the operator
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
commit](conversations-and-reach.md#reading-the-repository-from-a-conversation), which lets the Lead Product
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
`yoyo document update`, together, by provider reported cost ([the scheduled document pass and the weekly budget](../documents/keeping-documents-true.md#the-scheduled-document-pass-and-the-weekly-budget)):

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
[its own identity scheme](goals.md#architectural-invariants). A home that does not exist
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
[`yoyo stale`](goals.md#traceability-references-and-orphans)'s to report. An index that is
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
    at: <date>T<hh:mm:ss>Z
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
| `kind` | `brief`, `goals`, `non-goals`, `rules`, `design`, `specification`, `decision`, `part`, or `guide`. A `rules` document records the standing rules the operator gave as directives, so every role reads them as product intent. A `part` is a part description, filed in `docs/parts` ([part descriptions](../documents/keeping-documents-true.md#part-descriptions)). A `guide` is written for a person using or running the product, filed in `docs/guides`. |
| `title` | One line naming what the document is. |
| `supports` | The artifacts upstream of this one, by id: the goal a design serves, the brief a goal serves. Optional — the brief is the root and supports nothing. |
| `built` | How much of what it describes the code does: `proposed`, `partly built`, or `built`, and no other value. Carried by designs, specifications, decisions, part descriptions and guides, and refused on any other kind. A revision that leaves it out keeps it. A document of those kinds without it is listed by `yoyo document due` as needing review: its line opens "Not stated", and the reason is "its header does not say how much of it is built". |
| `parent` | The id of the one existing document this one sits under. A revision that leaves it out keeps it. On every write the harness puts a line under the title, `Part of:` followed by the chain of parent ids from the top, and replaces any line already there. |
| `passages` | The identities of the document's agreed passages, each with its `id`, its address `at`, its first `words`, the revision that last `changed` it, and `marked` where its owner marked it agreed. An `id` has the form `p12.3`, and at most 500 entries are kept, each `at` and `words` at most 512 bytes; a header outside those is refused. Only the harness writes it, when it records a revision of the text its owner wrote: each agreed passage keeps its `id` through rewording under its own heading, a new one takes one from that revision, and one removed loses its entry. A document written before then gains identities the first time its owner revises its text. A revision carrying no text, a retire and the folding of the header keep the field as it was ([passage identity](../../designs/passage-identity.md)). |
| `open_edits` | The edits to agreed passages with no outcome yet, at most 50, each with the `revision` that made it, the `passage`, the role that moves it `next` and when it was `opened`. A revision adds one for each passage its owner says is still `open`. It leaves when the owner settles it, or when a later revision changes the passage in more than wording, and is then listed under `settled`. A revision that would leave more than 50 is refused ([edit outcomes](../../designs/edit-outcomes.md)). |
| `settled` | The outcomes recorded later for edits that were open, the latest 1,000, each with the `revision`, the `passage`, the `outcome` and what it `names`, at most 1 KiB. An `outcome` is `already-true`, `existing-work`, `new-work`, `replaced`, `declined`, `wording-only` or `open`. |
| `evidence` | What is named as evidence for each agreed passage, at most 10 entries for one passage and 100 in all, each with a `name` used once in the document, the `passage`, its `kind` and what it `names`. The `kind` is `check`, naming one of the project's checks on main exactly as configured, with a `test` inside it where one is named; `judgment`, naming what is to be looked at; or `outside`, naming a system outside the repository, with the role that can read it as `reader`. Each text is at most 1 KiB, and a header outside those is refused. The role that owns the document adds and removes entries [in a write](../documents/writing-a-document.md#naming-the-evidence-for-an-agreed-passage). [Whether a passage has been checked](../reading-a-document-page.md#whether-a-passage-has-been-checked) is worked out from it. |
| `status` | `draft` (written, not yet active), `active` (what the product currently intends), `superseded` (replaced by a later artifact), or `retired` (stopped applying, not replaced). |
| `revision` | The number of the latest revision, counting from zero. Revision numbers are never reused, so an approval names one for good. |
| `changed` | The latest revision that said something: what changed (`created`, `amended`, `superseded`, `retired`), the role it was recorded under, when, and why. A revision that only gives a goals document's goals their identifiers raises `revision` and leaves `changed` as it was, and so does one that only settles open edits. The role must be the one that [owns the kind](#who-may-change-an-artifact). A creation or an amendment may also say what it did to the product's intent — `intent: consistent` or `intent: fundamental` — which on a document of the product's intent decides [whether it is approved without you](#approving-a-document). It also lists `outcomes`, at most 1,000, one for each agreed `passage` this revision changed, with that `passage`, its `outcome` and what that `names`; and `impact`, the writer's account of [what those changes affect](../documents/writing-a-document.md#what-a-change-to-an-agreed-passage-affects), absent on a revision that changed wording only and on one made before it was recorded. Both belong to this revision, so the next one that replaces this line replaces them, and the earlier ones stay in Git history. |
| `amended` | Written only where the latest amendment, supersession or retirement is not the revision `changed` names: that revision, with who, when, why and the intent. [`yoyo stale`](../documents/goals-and-staleness.md#what-a-change-upstream-leaves-stale) reads it, so a later revision never hides an amendment upstream. |
| `approved` | Optional: the latest [approval of the document](#approving-a-document), naming the revision it was given for. |
| `since` | Written beside `approved`: how many revisions after the approved one changed what the document says without being delegated to the Lead Product Manager. The harness counts it as it records each revision, and the approval state reads it. |

A header written before this form lists every revision under `revisions` and
every approval under `approvals`. It still reads, and the next write of the
document replaces it with the form above. A header carrying both forms, or a
`revision` with no `changed`, is refused.

Everything below the frontmatter is the document, and nothing about it is
prescribed here: a brief, a goals document, and a decision record have nothing in
common structurally. The one exception is a part description, which has six
sections and a size limit ([part descriptions](../documents/keeping-documents-true.md#part-descriptions)). A specification's own prose contract is the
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
conversation](../documents/writing-a-document.md)). What the harness owns is refusing a
document whose identity is missing, malformed, or claimed by something else,
[reporting a change recorded by a role that does not own it](#who-may-change-an-artifact),
and [recording your approval](#approving-a-document).

### Approving a document

Approving the brief and the goals is the one thing the design asks of you
routinely, and until it is written down it lives only in the conversation where
you said it — which leaves an approved goal and a draft one indistinguishable to
everything downstream. `yoyo artifact approve` records it in the document:

```sh
yoyo artifact approve brief --reason "approved in conversation"
yoyo artifact approve v1-goals --reason "approved with the adoption goal added"
```

```yaml
approved:
    revision: 1
    by: operator
    at: <date>T<hh:mm:ss>Z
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
of either that adds or removes a goal or was not approved as it stood before it, among them however it is marked. [Writing a document from a conversation](../documents/writing-a-document.md)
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
configured, or one that keeps its intent in a companion intent repository that
is not at the path `intent.repository` names. Where that repository is in
place, the approval lands through a run cut from its target branch, as above,
with that repository's own checks
([the companion intent repository's checks](runs.md#the-companion-intent-repositorys-checks)).
Where no run can carry it, the command says, for a write in the project's own
checkout:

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
as [`yoyo pause`, `yoyo resume`, and `yoyo release`](../choosing-what-the-factory-works-on.md#pausing-everything-and-resuming-it)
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
  approval: approved and amended since — given by the operator <date>T<hh:mm:ss>Z,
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
    at: <date>T<hh:mm:ss>Z
    reason: <item-id> - the autonomy goal names the Lead Product Manager
    intent: consistent
```

A creation or an amendment of a document of the product's intent recorded by
the Lead Product Manager as `intent: consistent`, with a reason that opens with
the work item that directed it, leaves the document approved: work naming its
goals is admitted exactly as before, `yoyo artifact show` says the approval
stands through that many rewordings, and
[`yoyo stale`](../documents/goals-and-staleness.md#what-a-change-upstream-leaves-stale) lists it as a
rewording rather than an amendment. One she writes from her conversation is
recorded as approved by her, not by you and not by a setting:

```yaml
approved:
    revision: 0
    by: product-manager
    at: <date>T<hh:mm:ss>Z
    reason: <item-id> - approved by the Lead Product Manager, who recorded this creation as consistent with intent; ...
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
ignored. One she writes from her conversation with no item named, where that is
all that keeps it from being hers, is not put to you at all: it is handed back
to her in the same reply, saying its reason must open with the work item that
directed it, and nothing is recorded until she writes it again. One that adds
or removes a goal is still put to you however its reason reads. What is checked is the shape of the identifier the reason opens with and
not that the tracker holds it; the reason is the record you follow to the
decision. An identifier with a digit in it, such as `example-a1b.4.2`, counts
however the reason goes on. One with none, such as `example-abcd`, counts where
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

**Your `approvals` configuration decides what is asked of you, but for one thing:
a revision that asks you a question about [what it
affects](../documents/writing-a-document.md#what-a-change-to-an-agreed-passage-affects)
waits for your approval whatever these settings say.** `approvals.brief`
and `approvals.goals` are `human` by default and `approvals.designs` is
`automatic`, deliberately rather than by inheritance: the brief and the goals are
what you state and what everything else traces back to, while a design serving an
approved goal is the architect's judgement about how, and approving each one is
the routine approval of each change that autonomy is the absence of. Approving the goals is the one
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

**Recording an approval decides one thing: what reaches the work queue.** An
unapproved document still loads, still governs what is downstream of it, and
stops nothing that reads it. What your approval of the goals decides is whether
work serving them is admitted without asking you — see
[what reaches the queue](goals.md#what-reaches-the-queue). Everywhere else, an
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
| `brief`, `goals`, `non-goals`, `rules` | Lead Product Manager | Asks questions and reports what it believes is wrong; a developer run, and a program manager in conversation, also [proposes amendments](protected-paths-and-proposals.md#proposing-a-change-to-a-document-you-do-not-own) |
| `design`, `specification`, `decision`, `part`, `guide`, `overview` | Architect | Identifies risks, asks questions, and reports what it believes is wrong; a developer run, and the Lead Product Manager or a program manager in conversation, also [proposes amendments](protected-paths-and-proposals.md#proposing-a-change-to-a-document-you-do-not-own), and a developer whose change makes a part description untrue corrects it in that change, all but its rules ([part descriptions](../documents/keeping-documents-true.md#part-descriptions)) |

A proposed amendment comes from a developer run's reply, or from the reply of a
role holding the permission in its conversation: the Lead Product Manager, a
program manager, or the developer, as
[proposing a change to a document you do not own](protected-paths-and-proposals.md#proposing-a-change-to-a-document-you-do-not-own)
says. Every other role puts its case to the owner as a question or as a report
addressed to that role.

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
conversation](../documents/writing-a-document.md). A role that
names a kind it does not own, or a home its kind is not filed in, is refused
before anything is confirmed and before you are asked about it. There is still no `yoyo artifact create`: a
command would need the document's prose typed at a shell, which is the
transcription the typed action exists to end.

**Reading.** A document whose header records a change by a role that does
not own it is **reported every time the artifacts are loaded**, as an
`unauthorized-revision` beside the [broken relationships](goals.md#traceability-references-and-orphans),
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
developer that simply opens the file. That is what the [check on protected
paths](protected-paths-and-proposals.md#protected-paths-in-a-developers-change)
is for, and it is why an agent with an editor in its worktree is no longer the
open case it was: the edit is refused before anybody reviews it, whatever the
revision log does or does not say about it.
