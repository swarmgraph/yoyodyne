---
id: protected-paths-and-proposals
kind: guide
title: Protected paths in a developer's change, and proposing a change to a document you do not own
covers:
    - internal/protectedpath
    - internal/amendment
checked_at: d9142b5f047c033ec0e5cd6a38b8f1967c9e5691
built: built
parent: artifacts
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-31T06:29:42.479447Z
    reason: The guide said the operator is asked a proposal's impact question on the owner's revision and not on the proposal, but the proposal's listing and the document page both show the question before any revision exists. One unregistered word in an unchanged paragraph is also reworded so the document passes its checks.
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-31T06:29:42.479447Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 177, for document-177.1 under the automatic approval policy
---
# Protected paths in a developer's change, and proposing a change to a document you do not own

Part of: overview > configuration > artifacts

This guide is for an operator writing work items, or deciding what a run may
change, once the product's documents are in place as [configuring artifact
homes, identity, and ownership](artifacts.md) describes. It answers which paths
a developer's change is refused from touching, how a work item grants one, which
paths no grant reaches, and how a role that may not edit a document proposes a
change to it and who decides that proposal.

## Protected paths in a developer's change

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
[held out of the run's change](../work/running-an-item.md) with Git's skip-worktree bit — which
lives in the worktree's index under `.git`, a directory the developer's sandbox
grants writes to. One `git update-index --no-skip-worktree` inside the run would
turn the refreshed export into a modification the harness commits, promotes, and
conflicts every other run against, so the export joins this check: a diff
containing it is refused, and the refusal names what the file is and how it got
there rather than only the path. The paths refused are the exports the harness
refreshes, so the two never drift apart.

**How it behaves.** The check runs in front of the deterministic checks, on every
attempt, over every path the change touches — tracked, untracked, and both sides
of a move. A change that touches one of these paths without a grant is refused
and handed back to the same developer inside the same repair loop a failing check
uses, spending from the same budget, and the refusal names how a grant is made.
Where the product [reports to Slack](../slack/slack-setup.md), each refusal handed back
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
and **not from its notes**. The check does not ask who typed a grant — it cannot,
because the tracker records no authorship the harness could check. What it relies
on instead is *when*: those four fields exist before the run starts and no part of
the harness writes to them, so a grant in one of them predates the change it
admits. The notes are the opposite — the harness appends each run's own record
there, including the reviewer's summary and findings — so a grant read from the
notes could be an agent's own prose, admitted to the next run of the same item.
That is the case this check exists to stop, so the notes do not count.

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
| .claude/settings.json | Claude Code |
| .claude/settings.local.json | Claude Code |
| .yoyodyne/roles/ | Yoyodyne, absolutely |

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
([configurable workflows](../../designs/configurable-workflows.md#the-authority-model)).
A grant naming .yoyodyne/roles or anything inside it is refused at the same
three doors and by the run before it claims the item, and a change touching the
directory is refused by the check on protected paths **whatever the item grants** — a grant of
`.yoyodyne`, which is still how an item admits the rest of the configuration,
does not reach inside it. The comparison folds case, because on a
case-insensitive filesystem .yoyodyne/Roles/ is the same directory. A person
changes a role definition by hand, and the operator's activation is what makes
it effective.

**The `intake` section of the configuration is beyond a grant too, though the
file around it is not.** It says where the harness reads messages from, which
rules decide what they start, and who is asked about them, and it is the
operator's alone ([scheduled message intake](../../designs/scheduled-message-intake.md),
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
an item admitted before this check existed. The developer contract names the same
paths for the case no check can catch — an item that describes the work without
granting anything, whose developer would otherwise spend attempts looking for a
way in.

The provider rows are short and evidenced rather than a guess at everything a
provider's sandbox refuses: an entry refuses work at admission, so a path added on
suspicion costs items nobody needed to refuse. They grow the same way they started —
something meets the wall and reports it. The role-definitions row is not one of
them: it is this harness's own refusal, decided in the design rather than met by a
run, and it is absolute by that decision.

**A done-condition is never written against one of these homes.** The check
above refuses a diff; what it cannot refuse is an item whose *done-condition*
lives in a document the run may not write — "the design's query list marks the
query as existing", "reconcile the design document's `yoyo status` entry", "her
ruling is recorded on the design". Such a condition is one no diff can meet, and
a run handed it lands what it can and parks on the rest. Three items did that in
one week, each caught by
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
reaches .claude/settings.json, .claude/settings.local.json, or
.yoyodyne/roles/, which stay beyond any grant as above. [How work flows](../work/running-an-item.md#what-an-item-may-ask-of-a-run)
states the rule from the item's side.

**The configuration directory is read the same way, by path alone.** A
done-condition that names a file under `.yoyodyne/` — `.yoyodyne/config.yaml`
— is refused unless the item carries a `Protected-path grant:` line covering it
(the file, or a directory around it), because a run's edit there is refused and
reverted and every repair attempt goes on it. The fixes are the grant, where the
change is already decided, or an executor naming the conversation of the role
whose work the change is, which keeps the item from ever being selected for a run.
Naming the directory itself or a folder inside it names no file and is not read,
and the role definitions under .yoyodyne/roles/ stay beyond every grant: they
are refused exactly as before.

**What a grant does not do.** It admits the path; it does not decide what is
written into it. The legitimate use of the exception is recording a change
somebody already decided — an approved amendment, an operator's decision — never
delegating the deciding, so a grant should name that decision, and the reviewer
is instructed to look for it: a granted path whose item names no decided change
behind the grant is a finding at major severity or higher. The check is a string
comparison and cannot ask this question; the reviewer can, which is why the two
halves sit where they do. A branch review is not asked it at all, because it
reads commits rather than the items their grants live in.

Nothing any agent produces during a run grants a path. A developer that
genuinely needs one says so in its summary and
[proposes the change](#proposing-a-change-to-a-document-you-do-not-own); the
grant goes into the item, which is not a developer's to write. Which role
maintains an item's text is a question about the fixed set of roles rather than
about this check, and this document does not answer it.

## Proposing a change to a document you do not own

A role that may not edit a document and has no way to say it is wrong has two
moves left, and both are bad: build against intent it believes is wrong, or edit
the document anyway. So there is a third: one block, in the contract, carried by
every role that has it. In a run that is the developer, which is the role that meets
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
a refusal is only ever shown to the role that earned it. The developer is the
only role whose run reply is read for the block, so it is the only one that earns
one there.

The Lead Product Manager and a program manager send the same block from a
conversation, for a document that is not theirs: this is how an edit you ask her
for to a design reaches the architect. They are told in the conversation whether
each proposal was recorded and why one was not. A proposal that asks for what one
of the same role's undecided proposals to that document already asks for is not
recorded a second time. The two are compared by the words they share, as a run
compares what its developer proposes again. The role is told in the same message
which proposal it joined, with its words, and where its own is a different change
it sends it again naming that proposal in its reason, and both are kept.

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

**A proposal says what its change affects, where it would change an agreed
passage in more than wording.** It does so in `impact`, in the form a document's
own revision uses, described with its four reasons and its one question in [what a
change to an agreed passage
affects](../documents/writing-a-document.md#what-a-change-to-an-agreed-passage-affects):

```json
{"proposals":[{"artifact":"v1-design","change":"...","why":"...",
  "impact":{"passages":[{"passage":"p12.3","answers":[{"item":"work-item-id","why":"it still holds, because..."}]}]}}]}
```

The harness holds the account to the same checks. A proposal whose account names
no agreed passage of the document, or leaves out something that depends on one it
names, is refused like any other the harness cannot keep, naming what is missing.
Only the proposer knows which passages the change would edit, so a proposal that
carries no account is still kept, and the owner answers for the change when
writing it. When the owner writes the change into the document, naming the
proposal, the revision starts from the proposer's account: its answers, its lines
on what follows and its question are added to the owner's own and recorded on the
revision.

A question the proposal carries is visible before there is any revision:
`yoyo amendment list` and `yoyo amendment show` print it under the proposal as
`asks the operator, because ...`, and the document page shows the proposal's
account with the passage it would change. The revision that carries the change
still asks you: it waits for your approval whatever the setting for its kind of
document says, including where you had already approved the proposal yourself.

**Nothing an unapproved proposal contains reaches the document, and neither does
anything an approved one contains, except that account.** A proposal carries what should become true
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
yoyo amendment list                       # what is waiting to be decided, and approved changes not yet written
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
conversation](../documents/writing-a-document.md).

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

The argument is also made on a repeating schedule, not only when you open the
conversation: one of the [recurring tasks](recurring-tasks.md) wakes the owner
with the undecided proposals, oldest first and bounded. It decides the ones
that are its own, and records what it recommends on the ones you decide —
approve, decline, or merge with another, with the reason — as one batch on the
firing's report, which is sent to you once as one decision list and named on
`yoyo status` until you have decided it.

**Any role that reads the tracker can read one proposal whole, by its id**, in
any turn or pass, including a pass an event of a named epic started, which is
given no list of proposals at all:

```yoyodyne-tracker
{"actions":[{"action":"read","amendment":"amendment-366e9e20"}]}
```

`amendment` replaces the work item's `id`, and names the proposal by its whole
id or by at least eight characters of it that name exactly one, as a decision
does. The read returns the document the change is to and the revision of it the
change was written against, who proposed it, from which run or conversation, and
for which work item where there is one, who decides it, whether it has been
decided and by whom, whether an approved change has been written yet, and the
whole change and reasoning. It returns at most 8 KiB and says where it was cut.
It decides nothing and changes nothing. A proposal raised before the harness
recorded the revision says so, and names the time it was raised so the
document's own revision list shows which revision stood then.

The reviewer is deliberately not given this block. What it finds wrong with a
change is a finding, which decides whether the change is repaired; a reviewer
that could also propose amendments would have two ways to say one thing. Work the
Lead Product Manager cannot place under a goal is not a proposed change to a
document either: she raises it as a concern, which stops and asks you.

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
it exists to prevent. No run compares a proposal against one an earlier run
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
