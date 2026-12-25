---
id: document-identity
kind: guide
title: What identifies a document, how it is approved, and what checks the set
covers:
    - internal/artifact
    - internal/artifacthome
    - internal/conformance
    - internal/cli/artifact.go
    - internal/cli/artifact_check.go
    - internal/cli/conformance.go
checked_at: 9d29ad5dcb12aa8425d45ecc24eaaeaeb587fe11
built: built
parent: documents
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-12T16:00:00Z
    reason: 'Moved from the sections of docs/artifacts.md on artifact identity and on asking all of the checks at once before a tag into the guides folder (splitting the artifacts guides, the last piece, yoyodyne-9hg1.5). The text is moved word for word, with an opening paragraph added and its links repointed for the new folder; docs/artifacts.md is left as a page of pointers.'
---
# What identifies a document, how it is approved, and what checks the set

Part of: overview > documents

This guide is for an operator maintaining the brief, the goals, the designs,
and the decision records, and for anyone reading what the harness says about
them. It answers what identifies one of these documents and what its header
records, where they are kept, how your approval is recorded and what it
decides, who may change which document, where a defect in one fails, what the
index at the door of each folder says, and what `yoyo conformance` checks
before a release is tagged.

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
repository](../configuration/finding-the-configuration.md#keeping-the-configuration-outside-the-repository)
may keep them — the brief, the goals and every other specification, the designs,
the decision records, and the invariants — in a [companion intent
repository](../configuration/finding-the-configuration.md#keeping-the-intent-outside-the-repository-too)
instead: a Git repository of their own in the project's directory in the machine
home, which `yoyo init --external --intent` creates and `--intent-from` clones.
The homes keep their names; every reader of them, from `yoyo artifact list` to
the context a developer and a reviewer are handed and the management
conversations' picture of the product, resolves them in the companion repository
where the configuration names one and in the project's repository otherwise.
What they are does not change. A document the harness confirms, and an approval
you give, land in that repository through a run cut from its target branch,
with that repository's own checks and an independent review
([the companion intent repository's checks](../configuration/runs.md#the-companion-intent-repositorys-checks)).
Where no such run can be cut, because the repository is not at the path
`intent.repository` names or no reviewer is configured, a write lands in that
repository's checkout instead, for you to commit there. The command says so,
naming that repository rather than the project's checkout; no developer run
starts from that checkout, so it does not say a run will refuse to start over
the uncommitted file the way it does for a write in the project's own checkout.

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
[reported by `yoyo stale`](goals-and-staleness.md#what-a-change-upstream-leaves-stale), naming both. The
[configuration guide](../configuration/artifacts.md#product-specifications) has what is carried
where and what happens to a document that does not fit.

Your approval of one of these documents lives in the same frontmatter, and it is
recorded against the revision it was given for:

```sh
./bin/yoyo artifact approve v1-goals --reason "approved in conversation on <date>"
```

That is what makes an approved goal and a draft one different things to
everything downstream, instead of two identical documents whose difference lived
in a chat log. Because the approval names a revision by a number that is never
reused, a document amended after you approved it reads as
approved-and-amended-since rather than as approved — the approval still stands
for what you gave it for, and the document as it now reads is not that.

**An identity revision is not an amendment.** Giving a goals document's goals
[identifiers](goals-and-staleness.md#goals-and-what-work-serves-them) — adding the bracketed name an
entry opens with, or changing one — changes no goal's words, so it is recorded
as an `identified` revision rather than an `amended` one. Your approval stands
through it, admissions against its goals are exactly what they were, and
[`yoyo stale`](goals-and-staleness.md#what-a-change-upstream-leaves-stale) reports nothing for it. It
is the owning role's write and needs nothing from you:

```sh
./bin/yoyo artifact identify v1-goals --body-file v1-goals-body.md \
  --reason "<item-id> - goal identifiers recorded"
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
`<item-id> - the autonomy goal names the Lead Product Manager` — leaves
the document approved, leaves admissions against its goals exactly as they
were, and is listed by [`yoyo stale`](goals-and-staleness.md#what-a-change-upstream-leaves-stale) as a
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
The [configuration guide](../configuration/artifacts.md#approving-a-document) says what else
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

**Recording an approval decides one thing: what reaches the work queue.** An
unapproved document still loads, still governs what is downstream of it, and
stops nothing that reads it, and approving writes nothing but the approval — the
document itself stays the owning role's to change. What your approval of the
goals decides is whether work serving them is admitted without asking you, which
is [`approvals.work_items`](../configuration/goals.md#what-reaches-the-queue) to say:
it is `human` until you set it otherwise, and every item is put to you. Set it to
`automatic` and your approval of the goals document is what lets work serving
those goals into the queue — so a goals document nobody approved, and one amended
since you approved it, are documents nothing is admitted under — an identity
revision is not an amendment for this, so recording identifiers puts nothing
back to you, and neither is a consistent rewording the Lead Product Manager
recorded. Everywhere else
an amendment after approval changes what is reported about a document rather than
what is allowed. The
[configuration guide](../configuration/artifacts.md#approving-a-document) has the schema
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
conversation](writing-a-document.md) takes. What runs on every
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
decides](../reporting/what-agents-report.md#what-agents-propose-changing-and-who-decides).

A revision's reason is also read back to the tracker, in one narrow way. A work
item a role's conversation carries — admitted with `executor:
conversation:architect`, say — is closed by the harness when a document that
role owns records a revision, by that role, whose reason *opens* with the
item's identifier: `<item-id> - side conversations designed`. A reason
that mentions an item further in is about something else and closes nothing.
Where the item's text names documents that role owns, by path, by file name,
or by an identifier of three or more words or with a digit, it closes only once each of them has such a revision; one in a document it does
not name is noted on the item and leaves it open. A parked item is left open
whatever is revised, until the Lead Product Manager closes, retires or releases
it. So when the revision is the
landing of a tracked item, write the identifier first, in each document the
item names, and when it is not, do not. [How work flows](../work/choosing-the-work.md#work-a-conversation-carries)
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
[configuration guide](../configuration/goals.md#traceability-references-and-orphans)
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
runs both ([the companion intent repository's checks](../configuration/runs.md#the-companion-intent-repositorys-checks)).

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

Run inside a worktree of the repository the configuration names, as a document
landing runs it, the command reads the worktree rather than the shared checkout
the configuration points to, so a document is judged on the change that carries
it. It then reads the shared checkout too, the target branch as this machine
holds it, and lists a defect both have apart, under a line saying the target
branch already has it and the change is not failed for it. Only what the
change adds makes it exit non-zero, so one bad document already on the target
branch does not stop every later document landing, nor the run that retires
it. Run in the shared checkout itself, every defect fails as before. A project
that keeps its intent in a companion intent repository is not compared this
way, and `--json` carries the defects the target branch already has under
`already_on_target`.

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
generated. [`yoyo doctor`](../setting-up.md#checking-the-installation) reports one
that is missing or has stopped answering, and `yoyo setup` offers to write it,
which is how a project configured before these existed gets them.

## Asking all of this at once, before a tag

Each check above answers for one thing. `yoyo conformance` asks the whole set
together, which is what a release has to pass before it is tagged: the artifacts and their
references, the links the documentation makes to itself, the invariants, and
every admitted work item's attribution to a goal — with staleness surveyed
alongside.

```sh
./bin/yoyo conformance          # what the release cut runs before it tags
./bin/yoyo conformance --json   # machine-readable
./bin/yoyo conformance --notes  # the Markdown section a release's notes carry
./bin/yoyo conformance --notes --from-export  # the same, inside a developer run
```

It writes nothing to the checkout or to the tracker — a check must not be what
changed what it was about to judge — and exits 1 on a divergence, naming every
mismatch the check that found it collected. One record is written outside both:
the run of the workflow itself, under the harness's own state root, so what a
release was held to can be read back. Nothing prunes those, and one is written
per invocation.

A developer run can open neither the tracker nor that state root, and the
release item's run stamps its notes all the same. `--from-export` is for it:
the admitted work items are read from the tracker's export in the checkout,
`.beads/issues.jsonl`, the goals check's notes say so, and the workflow's record
is kept in a temporary directory removed when the command ends. The harness's
cut never passes it: it reads the tracker, and refuses a stamp whose verdict or
definition its own reading does not match.

Staleness is reported and never refuses, for the reason
[stale is not cancelled](goals-and-staleness.md#what-a-change-upstream-leaves-stale); work naming no
goal at all is likewise reported, because that is what work admitted before
attributions were checked looks like. What refuses is a claim that is wrong — a
file in an artifact home that is not an artifact, a reference or link reaching
nothing, an item naming a goal no goals document states or having lost the one it
recorded — and having checked nothing at all, which an unreadable tracker or
unreadable goals amount to.

The order the checks run in is not in the code. It is a
[workflow definition](../configuration/goals.md#the-release-readiness-workflow) —
project-owned data selecting actions the harness registered in Go — validated and
compiled whole before a single check runs. A project may write its own; nothing
it writes can make the release check perform anything beyond reading this repository and
the tracker.

[Cutting a release](../developing-yoyo/cutting-a-release.md#cutting-a-release) runs this before it
tags, and the passing result is stamped into that tag's notes — through a pull
request of its own, ahead of the tag, since the cut writes nothing to the
default branch — so a published release says what was true of the tree it
names.
