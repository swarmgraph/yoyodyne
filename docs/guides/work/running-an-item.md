---
id: running-an-item
kind: guide
title: How a run carries an approved item
covers:
    - internal/orchestrator
    - internal/gitworktree
    - internal/protectedpath
    - internal/checks
    - internal/admission
checked_at: 74e8965371e854fa6377eb57a1820e607b1df5d9
built: built
parent: developer-runs
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-07T00:00:00Z
    reason: moved out of docs/work.md into the guides folder, the work guide split by reader so no file is over about 60 KB; the text is moved, with work item identifiers, dates and times taken out of its running text
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-08T14:54:29.347809Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5656, for document-5656.1 under the automatic approval policy
---
# How a run carries an approved item

Part of: overview > developer-runs

This guide is for an operator who has approved a work item and wants to know what happens to it next: how a run claims the item and cuts its worktree, what it reads the item as waiting on, which checks the change has to pass before a reviewer sees it, what a repair round costs, and what an item may ask of a run. [What the reviewer is shown](what-the-reviewer-is-shown.md), [how a run ends](how-a-run-ends.md) and [landing an approved change](landing-a-change.md) carry on from where it stops.

`/work <beads-id>` and `yoyo run <beads-id>` execute the same thing. The run
claims the item, creates a branch and an isolated worktree outside your primary
checkout from exactly the branch the work will be promoted into, and asks the
developer for the change:

```sh
./bin/yoyo run --json "$work_item_id"
```

On success, the JSON result reports the run ID, branch, worktree, base commit,
change summary, checks, and agent summary.

Runs cut and remove worktrees in one repository beside each other, and Git
refuses a creation that crosses another worktree's creation or removal rather
than waiting for it — the entry it was reading gone from under it, or the
directory it was about to make its own entry in deleted with the last one. A
crossing is retried rather than failing the run, in every form Git reports it,
up to three attempts; where a watch session started the run, each retry is
named on the watch log with the item, the Git command, and Git's own words.
[A registration a run never finished
writing](../git-maintenance-and-a-diverged-target.md#a-registration-a-run-never-finished-writing) lists the
forms.

Before giving a new worktree `.beads/issues.jsonl`, the harness asks bd for a
fresh snapshot in your checkout rather than using the copy its base commit
carried. No tracker write rewrites the whole snapshot: harness writes disable bd's
automatic export with `BD_EXPORT_AUTO=false`, and the harness exports at most
every five minutes when the tracker changed, before a worktree is prepared, and
before any commit that carries the export
([the snapshot section](../waiting-out-a-network-or-tracker.md#tracker-export-snapshots-and-abandoned-temporary-files)).
The snapshot is published only after the export succeeds; a failed export
refuses worktree preparation rather than passing an older copy off as current.
That export is derived from a store Git is not
authoritative for and it is committed on a cadence of its own — a release cut,
not a run — so between cuts every commit carries a copy some number of items
behind, and a developer reading it for the work around its own would find items
admitted since simply absent. The copy is held out of the change the run makes:
it is not in the diff you review, it is not in what gets promoted, and it does
not conflict against another run that was given its own. Where your tracker's
export is ignored rather than committed, the copy arrives the same way and needs
no holding; where it is neither committed nor ignored, none is made, because a
copy there would arrive as a file the developer never wrote.

Which of the three it is, the harness asks Git in the new worktree, and Git's
exit code is the answer: a Git that exits 0 and lists nothing has said the
export is not tracked, and setup carries on. A Git that gives no answer — one
stopped at its time limit, or one that exits with an error — is asked once
more. If the second try also gives no answer, the run stops before any
developer starts. Its failure says which question was asked and how each try
ended, and it goes to the development manager like any other stopped run.

The hold itself is a bit in the worktree's index, which lives under `.git` — a
directory a developer's sandbox grants writes to, so one Git command inside the
run can undo it and hand the refreshed copy back as part of the change. The
export is therefore refused in the change as well, by the same check below that
refuses an upstream artifact home: a diff containing it goes back to the
developer with the mechanism named, and the promotion carries the export the
branch already had. What keeps a derived file
out of your review is a check made against the change rather than an index bit
surviving whatever ran in the worktree.

What the item waits on is read from the tracker at every point the run is about
to commit to work — before it is claimed or resumed, at the start of each round
of checks, and once more before the promotion — rather than trusted from
whatever readiness selection saw. A dependency link added to an item that is
already in flight therefore takes effect on that run: it pauses at the next of
those boundaries exactly as an unresolved directive does, keeping its claim, its
branch, its worktree, and its developer session, and it carries on when the work
it waits on is closed or the link is removed. **Nobody has to type anything for
it to carry on: a watching `yoyo work` session continues it.** Its item stays
claimed while it waits, so no queue ever offers it again. Every pull reads the runs
paused this way and asks the tracker what each item still waits on. One whose
work is all closed is continued in its own worktree and developer session,
against a developer slot and under a session's `--limit` exactly as a recorded
repair is fired, and under the same two switches: your pause and a held intake
both leave it paused, and the first pull after either lifts continues it.
A run you started by name that waits for GitHub's checks is the one exception:
a held intake is over what the harness chooses, so once GitHub has decided the
next pull continues such a run while the hold stands, and the run's record says
so (`continued_under_hold`). Your pause still stops it.
**Paused runs, runs whose GitHub checks have passed, and recorded repairs or
continuations of a kept change are all work a run has already written, and a
freed slot takes them in one order: the item's priority first, then the longest
wait, all ahead of fresh work.** The wait counts from when the work became ready
to be taken up: the decision being recorded, GitHub's checks being read as
decided, or, for a run paused on its dependencies, the pause. The priority is
the item's as the pull reads it from the tracker; where that reading failed or
does not hold the item, it is the priority the run recorded when it claimed the
item, for a paused run and for the stopped run a decision is about alike, so a
pull that could not read the tracker still puts priority before the wait. A
run that recorded no priority is taken after every one whose priority is
known. A paused run passed
over at a pull records why on its own run — the slots went to written work ahead
of it, which it names; a hold or your pause; a dependency still open; a stop
somebody asked for — and `yoyo status` shows that reason under the run in its
paused list, as "not continued since …". A recorded repair passed over for a
paused run ahead of it names that run on the item. The run writes on the item that it was continued, by whom
and why, at the moment its pause is lifted — so a continuation refused before
it got that far writes nothing there. A continuation that comes back without
the run going on — refused, or paused again — is said on the pass and left for
a quarter of an hour before a pull attempts it again, rather than being tried at
every poll. One declined only because no developer slot was free is the
exception: it is attempted again at the next pull, ahead of new work, because
the slot freeing is all it waits for and leaving it would hand that slot to new
work. So is a run that went on and pushed again, a new commit or the same one
later, and is now waiting for GitHub's checks on that push: it did its work, so
it is taken up at the first pull after GitHub decides those checks rather than
a quarter of an hour after it paused. One that comes back on the very wait it
was continued from went nowhere, and is left the quarter of an hour. A continued run takes the first free slot whichever slot it recorded: where
another run holds the one it recorded it goes on in the free one, a slot kept
for one kind of work included, and one that keeps its slot's endpoint pair is
switched to the new slot's own endpoints — that slot's pair, or the developer's
own endpoint where it has none — with the slot it left, the earlier and the new
endpoints, when, and why recorded on the run. A run waiting
on GitHub's checks that the development manager asked to have continued
through `run.recover` is continued by this same pass, once, rather than also
re-adopted; whatever the pass finds in its way — checks still running, no slot
free — is written onto her request, and the status line and
`run.inspect` show it, so the request never reads as carried out while nothing
runs. One whose work is still open is
passed over naming what it waits on, and the sweep leaves it alone however long
that lasts, rather than settling it after half an hour as it does a park
nothing continues. So does the sweep leave a run whose GitHub checks are still
running, or that is waiting for a slot. A run whose GitHub checks were read as
decided and that was taken up again is different: its wait is over, and once
no process holds it and its record has not moved for half an hour, the sweep —
which a watching session's maintenance pass runs, so nobody has to type `yoyo
reconcile` — settles it as a park nothing continues, keeping its branch and
worktree and charging no repair, and puts it in front of the development
manager. A stop recorded on such a run is honoured before any
continuation: the pull does not pick it up, and the next `yoyo reconcile` ends
it as the stop asked. One waiting for GitHub's checks is ended by the next pull
instead, under a hold or a pause too, with its branch and worktree kept.
**A run paused this way gives its developer slot back
as it records the pause.** A paused run has no process and spends nothing, so a
slot it held would stand empty for as long as the wait lasts.
So the next pull fills the slot, `yoyo status` lists the run under *Paused,
holding no developer slot* rather than under *Running*, and the slot counts as
free wherever capacity is said. Continuing the run takes a slot again under the
same `execution.max_concurrent_developers` limit, and a harness with no slot
free turns the continuation away exactly as it turns away a fresh reservation:
the run stays paused, untouched, until a slot frees — which is the continuation
declined for want of a slot above. That matters because a development
manager linking a dependency onto work already moving is precisely how a condition
gets added late, and a run that answered from selection-time state would develop
straight through the dependency filed to stop it — and spend review rounds on a change
that should never have been dispatched. Both the developer's context and the
reviewer's evidence state what the item waits on, and state it as `nothing` when
it waits on nothing, so neither can mistake an item this context happens not to
describe for one nothing blocks.

The dependency line also names each blocker's tracker status. Review evidence
carries the upstream item's title and explanation, or says when the tracker
could not supply them; at most eight explanations of 1,536 bytes each are
included. An undecided upstream is a reason to stop, not permission for a
developer to invent its design. A sound diagnosis can be approved as evidence,
and an item that cannot be met as written can be escalated, using the terminal
outcomes described below rather than spending repair rounds on missing work
the developer correctly declined to implement.

Then the change is checked for what it touched. The project configuration and the
artifact homes upstream of the work — `.yoyodyne/`, `docs/product/`,
`docs/designs/`, and `docs/decisions/` by default — are default-deny for a
developer's diff, because a developer that edits one is redefining what its own
work is measured against, and so is the refreshed export above, because it is
the harness's copy of a store no run writes to. A change that touches one without the work item
granting it is refused before any check runs and before any reviewer is asked,
and handed back to the same developer in the same repair loop a failing check
uses. An item grants an exception in its own text, on a line beginning
`Protected-path grant:`, so every exception is declared in reviewed item text
rather than discovered in a diff. A grant admits the path and decides nothing
about what goes into it, so the reviewer is told to read the item for the decided
change behind each grant and to raise a finding when none is named.
[Configuration](../configuration/protected-paths-and-proposals.md#protected-paths-in-a-developers-change)
has the details.

**The review bound is measured before the checks.** Straight after that check,
a run the harness will integrate itself renders its committed change the way
the reviewer's copy is rendered and measures it against the review bound
the patch is held to in [what the reviewer is shown](what-the-reviewer-is-shown.md) — the project's `review_limits`,
by default 256 KiB for the whole patch, 64 KiB for one uncommitted new file, 200
new files. The check and the reviewer's copy read the same values, so what the
check lets through is what the reviewer is shown. The developer is told these
limits when its run starts, beside what it must verify before
handing the change over. A change whose source or test files that bound would
keep out of the reviewer's copy could never be approved, since a source or test
file the patch does not show refuses an approval. So it is not checked and not
reviewed. The first time this happens on a run, the change goes back to its
developer with each such file's path, kind, size, the size of its diff where it
has one, and the bound it was measured against, and that spends one repair
attempt: a change can often be made to fit, by leaving out a generated or
vendored file, recording a large fixture as test data, or making a smaller edit.
A second refusal on the same run, or a first one that finds the repair attempts
already spent, ends the run at developing with the stop cause `review-bound`:
the item is blocked with the same lines, saying the change was already handed
back once where it was, and the development manager's docket entry carries the
same words. The branch and worktree are kept for her decision, which is usually
to split the item. A change whose only files over the bound are test data goes
on to its checks and review exactly as before, because an approval may be given
over omitted test data. [The guide to checks and review limits](../checks-and-review-limits.md#a-change-too-large-for-the-reviewer-to-be-shown)
has the details.

The change is then checked for whether anybody ran it. A developer's reply records
what it executed — the probe it ran in the worktree before it changed anything,
and the checks it ran against the change itself — and a change that records
nothing is handed back for it in the same repair loop, before the suite is spent
on it and before a reviewer is asked. A run that spends its attempts that way
stops in front of a person instead of reaching a reviewer. The probe is asked of
every run because it is nearly free and because what it catches is invisible
from the inside: an environment where nothing can be spawned at all looks exactly
like one nobody has asked yet, and a developer that never tries can write code,
report it working, and close a work item on it. What the probe answers is whether
commands run rather than whether they pass: a probe the developer records as
never having started ends the run at once, naming what refused, rather than
spending the rest of its context against a wall, and one that ran and failed says
the environment works and something else is red — so the run carries on and the
configured checks report it. The check half is asked only of a change the
declared checks would read, and
[what a developer has to have run](../configuration/runs.md#what-a-developer-has-to-have-run)
says how that line is drawn. What the developer executed is part of the
reviewer's evidence either way.

Then the configured checks run in that worktree. Their passing result is bound
to a versioned fingerprint of the recorded base and every changed path, including
its Git file mode and its content: a regular file's blob or a symlink's target
text, read without following the link. Deletions and other file types are named
too. Changing the executable bit or retargeting a link therefore loses the
checks' credit, just as changing a file's bytes does; the changed tree needs
fresh checks before it can be integrated.

At admission, `relevant_goals` records the goals potentially affected by the
work beside the one it serves. Each entry must resolve against the recorded
goals by the same rules as the served goal. The list is stored in the tracker's
metadata, independently of append-only notes. A tracker `update` replaces the
list when supplied; omitting it keeps the earlier list, and `[]` clears it.
Listings and reads show the list, and a survey names admitted items with none
recorded so the Lead Product Manager can assess them. Older work is still
allowed to run; the harness does not guess its relevant goals. Both the
developer's briefing and the review bundle label these as goals the change must
not break. They supplement the standing goals, which apply to every item.

Every admission also records a kind, `bug` or `feature`, as the item's tracker
type; an admission that states neither is refused, and an item carrying the
`bug` label reads as a bug. A survey names the open items with no kind, and an
`update` gives one. See [the conversation guide](../conversation/the-conversation.md) for the field.

## When the reviewer asks for repair

A verdict of `repair` returns the findings to the same developer, up to
`execution.repair_attempts_before_replan` attempts, before the run gives up and
records a blocker. That budget is not always the last word: a development
manager who decides the change is worth another go can hand the item a grant of
further attempts, and [`yoyo triage
repair`](../conversation/deciding-stopped-work.md#deciding-what-becomes-of-stopped-work) re-enters that
run's repair loop on the change it already has rather than starting the item
over. Its opposite is `yoyo triage rerun`, which starts a fresh run of the item
for a change whose ground moved, from the change the stopped run kept where its
branch is still there. **A watching `yoyo work` session fires whichever of
the two she recorded, at the first pull with a developer slot for it, without
anybody typing either command**, so the verbs are what fires a decision now rather
than at the next pull; every check they make refuses the pass in the same way, and
every refusal is written onto the item and shown on her docket entry naming the
check and what would clear it.
**The two are different acts with different accounting** — one spends the item's repair grant and the review rounds that
grant buys, the other spends its re-run budget — and neither of them is `yoyo
run <beads-id>`, which is you naming an item rather than carrying out a decision
somebody recorded about a run that stopped. `yoyo run` enforces that difference
rather than relying on it being understood: an item whose last run stopped with
its change preserved on a branch is refused a fresh clean run, naming both the
repair that would continue the change and the re-run that would start a fresh
run deliberately, carrying the kept change forward (with any conflicts left for
its developer to resolve, or starting from the target branch where that
change's branch is gone), because a fresh worktree off the target branch looks perfectly
valid and a developer given one delivers an empty change or reinvents the work.
The repair goes the other way about it: it names the run it re-enters, and what
carries it out can re-enter that run or refuse and nothing else — no reservation,
no claim, and no worktree. So a repair cannot arrive as a fresh run however it
was dispatched, and `yoyo run`'s refusal is what catches the dispatches that
never said they were repairs at all.

Not every round an item is charged for is one it cost. A round whose diff is
empty **and** whose run recorded a cause outside the work — the worktree it was
handed held none of the change, the primary checkout carried state the harness
does not own, the checkout of its worktree was ended by the budget the harness
gave it, the sandbox could not be entered, the build that dispatched it
predated the decision it was carrying out — is a **round refused from outside
the work**: what the round was handed held nothing to work on, so as the run settles the harness gives
back the review round it was charged against the item's cap and the granted
repair round the continuation consumed. The grant itself still stands and can be
carried out again once somebody puts the change back, and no sequence of these
walks an item toward an escalation it never earned. Both halves of that are
required. A cause on its own excuses nothing — a round that recorded one and
delivered a change anyway spends as any round does — and an empty delivery with
no cause recorded is in no class at all: nothing is given back, because nothing
was refused, and the run stops on its own repair budget. What such a round is
not charged is a review round, and that is the cap's own rule rather than this
class's — the cap counts only a verdict requiring repair against a change that
was present, so a reviewer shown an empty diff charges the item nothing whatever
it said, and what bounds a developer that delivers nothing is the run's repair
budget it spends doing it. [What spends a round and what does not](../configuration/triage-thresholds.md#what-spends-a-round-and-what-does-not)
states the whole rule. The diff that
has to be empty is what **that round** added, which is not the same question as
whether the worktree differs from the base commit: a round of a repair grant runs
in the worktree earlier rounds already filled. Where the harness refused before
anything that round would have delivered could exist — no agent invoked, or an
invocation the machine never started — the round added nothing whatever the
worktree holds, and the refusal says so rather than the worktree being asked.
Where it applies, the run's record, the docket entry, and the thread all say so
beside the counters, because a stoppage whose last round was refused means
something different about how close the item is to its cap — including the two
cases where the item does not stand where it did: the round the harness
classified and could not write the return for, and the round another process is
credited with. Every one of those surfaces says both out loud rather than
claiming the item stands where it did.

That second case is the other direction this accounting can fail in, and it is
guarded the same way. A round is counted under the developer attempt that
produced it — the run it was made in and how many repairs into that run it is —
and a run picked up again after its process died is that same run at that same
attempt number, so the attempt alone would let a refusal in the new process give
back a round the process before it spent on a verdict the item really got. So the
count carries the process that charged it as well, and only that process is ever
given the round back; a return from any other is refused and the round left
spent.

Three of those four causes are recognized today. The last one is not: a stale
build does not refuse, it proceeds, so there is no refusal to hang the cause on.
Half of what recognizing it needs now exists — **every run records the revision
the harness that reserved it was built from**, alongside the account and the
configuration, and so does every line in the cost log, every conversation record,
and every round of an inter-role exchange. What is still missing is the other
half: which build carried out each triage decision, and the comparison between
the two at dispatch. Until that exists a stale dispatch reaches the class only
through whichever symptom it trips — which is how the field cases reached it, as a
handback holding none of its change — but it is now answerable after the fact
from the records alone, which is what those cases could not be.

### What a repair is given

Beside the
reviewer's findings, or the failing check or other failure being repaired, every
repair's prompt carries two things:

- **The development manager's decision.** Where she ordered a repair of the run,
  her recorded decision and her whole reason, with the statement that it takes
  precedence over the findings where they differ and that the developer names in
  its summary each finding left because of it. It changes nothing the work item
  asks for and lifts no check or review. Where she ordered none, the prompt says
  that the harness handed the failure back itself, and quotes any other decision
  of hers about the run.
- **The work item as it stands when the repair starts.** The item is read again:
  its title, description, design guidance and acceptance criteria, each where it
  changed since the run started (at most the first 16 KiB of each), and the notes
  added since (at most the latest 24 KiB). Anything cut is said, and so is an
  item that could not be read again. The review of that repair is made against
  the same text. A run started before this was recorded is given the item whole
  within the same limits.

A repair of a change the merge queue's reviewer sent back is given every finding
of that review whole. The hand-back's reason holds only a cut summary; every
finding is kept with the candidate, on the hand-back, and on the run's record
under `check_failure.queue_review`. A change sent back before they were kept is given
the summary, and is told that the findings are left out.

A merge queue candidate that carries several approved changes is reviewed once,
and its reviewer is given each change with its own work item, to judge each
against its own item. Its verdict does one of three things. It approves the
candidate, which lands every change in it. It refuses named changes: a repair
whose `refuses` field lists their merge queue entry ids, and then each of those
changes is handed back to its own run, under that run's own repair attempts,
exactly as if it had been refused alone; no other change is handed back or
charged, and the rest are built into a new candidate without the refused ones
and checked and reviewed again. Or it refuses the candidate as a whole, a repair
naming no change, which no one change answers for: it goes to the development
manager, and its reason names every change the candidate carried. The verdict
is recorded against the candidate commit and its list of changes, so it never
counts for a candidate carrying a different list. A candidate of one change is
reviewed exactly as before, and `yoyo status` lists every change a candidate of
several carries, saying which its reviewer refused. For now the queue still
builds every candidate from one change
([the merge queue](../configuration/merge-queue-integration.md#integrating-through-a-merge-queue)), so this applies once it builds candidates
of several.

## What an item may ask of a run

The check above refuses a *change* that touches an artifact home the item did not
grant. It cannot refuse an *item* whose done-condition lives there — "the
design's query list marks the query as existing", "reconcile the design
document's `yoyo status` entry", "her ruling is recorded on the design" — and a
run handed one of those does what the check lets it and parks on the rest, with
the reviewer naming the clause after the run has spent itself. A precondition or
an edit the done-means implies is structure at admission, not a finding at review.

So it is structure. **A done-condition that names a document a developer run
may not write is refused where the item is written**, unless the item grants the
path. A creation, an update that rewrites the description, or a proposal whose
"Done means" clauses or acceptance criteria name a document the product,
designs, decisions, or invariants homes own is refused with the clause quoted
and the fix named. A document is named by the path of a file in one of those
homes, or by a phrase whose subject is the document itself: its name with the
noun `design`, `document`, `decision`, or `record` beside it ("the machine-home
design"), or a name that ends in such a word, or in `goals` or `rules`, on its
own, so "the v1 goals" names `docs/product/goals/v1-goals.md` and "the
slack-reporting design" names `docs/designs/slack-reporting-design.md` as surely
as the path does. A home's own path, or a folder inside one, names no document,
and neither does a design's name used as ordinary words about something else —
"the machine-home project directory" is a folder, "the program manager records
its report" is the role acting — or a file of the design's name written without
the home's path. The fix is one of two things:
take the clause out of what done means and say that the document's owner (the
architect for a design or a decision record, the Lead Product Manager for a product
artifact) amends it through the governed path once the run's summary names what
there is to record; or, where the change behind it is already decided, carry
the grant on a `Protected-path grant:` line. Only the done-conditions are read —
the acceptance criteria whole, and in the description the sentences from a
"Done means" to the end of their paragraph — because an item cites these
documents in nearly every description as the design it builds against or the
ruling it obeys, and a citation is not a condition; measured over the 596 items
this tracker held when the check was written, reading every clause would have
refused a fifth of the backlog, and reading the done-conditions refuses ten,
each of which names a document as something the work leaves in a state.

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

**The run repeats the test on the item it is handed**, over the acceptance
criteria as well as the description, before it claims the item: an item whose
criteria were written with the tracker's own command, or admitted before the
check existed, is refused at the start of the run rather than parked at the end
of it, and nothing is spent — no worktree, no claim, no attempt. The refusal
says the same thing admission's does, quoting the clause, so what a run refuses
and what admission would have refused cannot come apart. Neither check reaches
.claude/settings.json, .claude/settings.local.json, or .yoyodyne/roles/,
which stay [beyond any grant](../configuration/protected-paths-and-proposals.md#protected-paths-in-a-developers-change)
whatever an item says.
