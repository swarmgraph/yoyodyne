---
id: merge-queue-integration
kind: guide
title: Integrating through a merge queue
covers:
    - internal/config
    - internal/orchestrator
    - internal/runstate
    - internal/gitworktree
    - internal/publish
checked_at: ad65c9cf1822110d68a209e3b3a7549ab18900f7
built: built
parent: configuration
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-16T04:06:25.116927Z
    reason: 'Merging the merge queue designs into one (yoyodyne-lssw.3): the guide''s one link to landing-code-changes-together, in the paragraph on how many code changes share a candidate, now points at section 5 of the merged merge queue design, which states the same rule, so the old design can be retired. Revised whole because the guide''s only section heading repeats its title. Every other line is unchanged from main ca0f28d8.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-16T04:06:25.116927Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6220, for document-6220.1 under the automatic approval policy
---
# Integrating through a merge queue

Part of: overview > configuration

This guide is for an operator setting up or changing, in
`.yoyodyne/config.yaml`, whether approved changes land through the harness's
merge queue, and how that queue checks, orders, and lands them. It was split
out of [configuring publishing, branches, and promotion](publishing.md); what a
run does without the queue when its target moves is in
[losing a race for the target branch](target-branch-races.md).

[The configuration index](../../configuration.md) lists the other configuration guides.

## Integrating through a merge queue

A run that loses a race for its target replays its change, checks it, and has
it reviewed again ([losing a race for the target branch](target-branch-races.md#losing-a-race-for-the-target-branch)). With several
runs landing on one branch that is work repeated on every race. A merge queue
does it once per landing instead, on exactly what lands:

```yaml
execution:
  merge_queue: false   # the default; true integrates through the queue
```

**Off, which is the default and what a file without the key means,** nothing
changes: a run promotes its own approved change, replaying it onto a target
that moved and earning its checks and a fresh review again first, exactly as
[losing a race for the target branch](target-branch-races.md) describes.

**On, a run that earns its approval admits its change to the queue of its
target branch and ends.** What it must pass is the same — the protected-path check,
the configured checks, and an independent review of the change — and is read off
the run's record before anything is admitted. What the run no longer does is
check its approved change whole a second time where the change goes to the
harness's own queue ([where the whole suite runs](where-checks-run.md#where-the-whole-suite-runs)),
promote the change, or replay it: the change is committed as it was approved,
admitted as the queue's next entry, and the run ends succeeded with its item
still claimed and its branch and worktree kept, because the queue may hand the
change back to it. A run waiting in the queue holds no developer slot, so the
next item starts beside it, and the claim audit leaves its item alone. The
item's notes say which queue and entry the change waits in. Once the queue holds
the entry, nothing ends the run as failed while the entry stands: where the
run's own record will not take the admission, or the ending after it, the run
is left in flight, and the next sweep of interrupted runs finds the entry,
writes it onto the run, and ends the run waiting on the queue. Only the queue
ends the wait, by landing the change, handing it back, or withdrawing it.

**The queue lands only a candidate it verified itself.** For the first waiting
entry, in the order the queue is worked, the harness builds a candidate in a
checkout of its own: the target branch as it stands, with the approved head
merged onto it. That candidate is what would land, so it is what is judged:

- the protected-path check is asked of every path the candidate changes, against
  what the entry's work item grants, before anything runs on it, and its answer
  is recorded on the candidate: a candidate with no such answer, or one that check
  refused, earns no landing whatever its checks and review say;
- the configured checks run on it whole, told
  `YOYODYNE_CHANGED_GO_PACKAGES=./...`, so a race check among them is the full
  race check on the change combined with the target; a confirmed document's
  candidate runs `document_checks` instead, where you declare any
  ([the document checks](runs.md#the-document-checks));
- an independent reviewer, under the run's account and charged to the run and
  its item as review spend, is asked whether the change combined with what the
  target now carries still does what the item asks. It is given the
  developer's summaries recorded on the run and the summary of the review that
  approved the change, or told that the record holds none. Those are claims for
  it to weigh; its verdict on the candidate is its own.

The approval the run earned admitted the change; it authorizes no landing, and
evidence about one candidate never answers for another. The target moving while
a candidate is checked or reviewed sets that candidate aside and builds a new
one on the moved target, charged to nobody. The landing itself takes the
target's promotion lease, reads the operator's pause, the item's directives and
dependencies, and the integration approval policy again, checks the candidate's
protected paths again, and moves the target only from the base the candidate was built on:
a local fast-forward on an unprotected target, and the candidate's own pull
request (on a branch named `yoyodyne/merge-queue/<entry>`) on a protected one,
which the local target follows once the forge's merge is confirmed. The landing
is then recorded on the run as its integration and the item is settled the way
a run's own landing settles it. The run's own pull request is closed with a
comment naming the entry that landed it, and the run's branch and the queue's
candidate branch are deleted from the remote on the commit the harness last put
there, so neither is left open; a failure to tidy them is said on the queue's
pass and holds the landing up in nothing.

**The next entry is checked while the first one is.** On a target the harness
moves itself, in a project that does not publish, a candidate lands as exactly
its own commit, so the queue builds the next waiting entry's candidate on top
of the first entry's candidate, as if it lands, and runs its protected-path
check, checks and review beside the first one's. It checks at most one entry
ahead, and the pass lands the first entry once both are done. The candidate
checked ahead is a commit of its own with its own recorded base, and its
evidence is bound to it alone; it lands only if, as the promotion lease is
taken, the target is exactly the commit it was built on. Where the entry before
it fails, is withdrawn or handed back, or lands as any other commit, the
candidate checked ahead is thrown away — recorded as `base_not_landed` — and
built again on the target as it stands, and nothing is charged to its change;
nothing found on it is handed back on its own account, and a check that fails
on it is run on its base only once that base is the target. A project that
publishes lands every candidate through a pull request, and the forge lands
that with a merge commit of its own above the candidate, so the target never
becomes the candidate: nothing is checked ahead there.

**The candidate's checks and review pass the doors a run's do.** Nothing starts
while the operator has paused harness activity (`yoyo pause`), and the review
also waits out a provider nobody can reach, a usage limit already known for its
account and model, and a provider that is not installed or not logged in. A
provider refusing the review earns nothing and is asked again later. Holding
intake does not stop the queue: what it lands was approved already, which is
the "let what is running finish" half of the hold.

**A candidate's merge is asked for directly, and only on the target it was
checked against.** The queue never turns on GitHub's merging when ready for a
candidate. Holding the target's promotion lease, it reads the target on the
remote, and asks GitHub to merge the candidate's pull request now only if the
target is still at the commit the candidate was built on. If the target has
moved, no merge is asked for: the candidate is built again on the target as it
stands and earns its checks and review again, and no repair attempt is spent.
GitHub refusing the merge because the pull request is not up to date with the
target, or because the target moved during the merge, is treated the same way,
and so is GitHub reading the pull request as conflicting, or refusing it for
anything else, where the target on GitHub is then found off the candidate's
base. Just before asking, the queue also asks GitHub
whether it would merge the pull request now; while it would not yet — a
required check still running, or GitHub still working out whether the pull
request can merge — or while its answer cannot be read, nothing is asked for,
and the next pass reads the target and the pull request again. That wait has the same limits as a merge GitHub
holds, described below, so a candidate GitHub never comes to merge does not
hold up the entries behind it.

**A candidate on GitHub is withdrawn as soon as the target moves off it.** On
every pass, and whenever the queue sees the target move while it verifies an
entry, it looks at each candidate it has pushed to GitHub and not landed. Where
the target has moved off the commit that candidate was built on, by the
harness's own merge or by a person's, the candidate's pull request is returned
to draft, any merging when ready a person turned on is turned off, and the
entry is built again on the target as it stands, earning its checks and review
again. No repair attempt is spent, and the pass and the candidate's record name
the commit the target moved to. GitHub answering that it "can't disable
auto-merge for this pull request", which is what it says when none was turned
on, counts as nothing to turn off. Where GitHub will not turn merging when ready
off for any other reason, the candidate is left as it is, the pass says so in
GitHub's words and ends waiting rather than stopped, and the next pass asks
again, so nobody has to run `yoyo queue retry` for it. Where the local target cannot follow GitHub's,
because somebody's work in the checkout is in the way, the candidate is left as
it is and the pass says so. A candidate whose own pull request a person merged
is that candidate landing, and is recorded as below. GitHub can still merge
another pull request in the moment between the queue reading the target and
asking for its merge; only the branch rule "Require branches to be up to date
before merging" on the target closes that moment, and `yoyo doctor` reports it
missing whether `execution.merge_queue` is on or off. Only a person can turn it
on; the harness never changes repository settings.

**A candidate's pull request is a draft until the harness merges it.** The
queue opens every candidate's pull request as a draft, whether it opens it for
GitHub's required checks while the review runs or when the candidate lands.
GitHub refuses to merge a draft, so nobody can land a candidate before its
checks and review finish. GitHub still runs its checks on a draft. The harness
marks the pull request ready only in the step that merges it: holding the
promotion lease, once the candidate's checks and review passed and GitHub says
every required check passed on the candidate's commit, it marks it ready and
asks for the merge straight away. While GitHub's checks are still running, the
pull request stays a draft and the pass says so. A GitHub that cannot be
reached while the pull request is marked ready is waited out like the merge
itself: nothing is handed back and no repair attempt is spent. Where GitHub
still will not merge the pull request a few seconds after it was marked ready,
it goes back to draft and the next pass tries again. Before a new candidate is
pushed to the same branch, when an entry is withdrawn, and when the target
moves off the candidate, the pull request is returned to draft and GitHub is read back until it shows a draft. A person may
merge a candidate the harness marked ready: the landing is confirmed exactly as
the harness's own is and recorded as merged by the person GitHub names. A merge
of a candidate the harness had not marked ready is confirmed the same way, and
the harness also files a critical report for the development manager naming the
merge and who GitHub says made it, because the commit that landed may not be
the one that was approved. The harness changes no repository setting for any
of this. Your CI jobs must run on draft pull requests, which GitHub's default
pull request events do; a job that skips drafts leaves a required check that
never starts. An entry handed to GitHub's own merge queue is not kept a draft,
because that queue takes none.

**A failing candidate is the change's only where the target passes.** The queue
runs no checks of the target's own, so a check that fails on a candidate is run
once more on the target at the candidate's base. Where the base passes it, the
failure is the change's together with what the target did since it was
written. The first time this happens to a run, the hand-back gives the run one
attempt to catch up, as a change that no longer merges gets: the run is put
back live at its developer attempt, the reconciling sweep hosts it, the change
is moved onto the target, the developer session that wrote it is given the
failing check, its failing tests and the end of its output, and the change is
checked and reviewed again and rejoins the queue by itself, charged no repair
attempt and no fresh run. The item is told, naming the failing check and its
tests, and is not blocked. A failing check or review after the attempt goes
round the repair loop under the run's repair budget as any run's does. A run
that already used that attempt, or cannot take it, is handed back for repair
under the run's own repair budget, or, with that spent, put to the development
manager, and the hand-back says why it got no attempt.
Where the base fails it too, the failure is the target's: the item a red landing
files for that check on that branch is found or filed, nothing is charged to the
change, and the entry steps aside for the entries behind it — one of which may
be the fix — and is built afresh once the target moves. A required check
GitHub runs is read the same way, from GitHub's result for it at the base, with
one difference: where GitHub's log puts a failing test in a directory the
candidate changes, the failure is the change's and it is handed back in that
pass, whatever the check did at the base, because the target failing the same
check in some other test does not explain a test the change reaches. A head that will not
merge onto the target at all, because the target moved while it waited, is
first given one of its run's three reconciliation attempts rather than a stop: the run is
put back live at its developer attempt, the reconciling sweep hosts it, a
new developer session reconciles the conflict on top of the target, and the change is
checked again and rejoins the queue by itself, charged no repair
attempt and no fresh run. A restart onto a new build that cuts off the step moving
the change onto the target leaves the run at that step, and the session that
comes back makes the move and the same attempt, so the restart spends none of
the three. The harness compares the resolved change with Git's own
merge of the approved head onto the same target: where every file outside the
conflicting ones is exactly as that merge leaves it, the change rejoins with no
review in between, on the approval of the head it resolves, and the queue's
review of its candidate is its one review, by a reviewer who wrote none of it
and is shown each conflict and how it was resolved. The entry names the approved
head and the resolved head apart, and nothing calls the resolved head approved
until that review approves the candidate. Any other resolution is reviewed
before it rejoins, and so is every later one of a run whose resolution the
candidate's review refused, or whose project has a person approve integration (`merge-queue-behind` in
[run stops](../run-stops/causes-and-refusals.md)); while every developer slot is taken, the queue
gives it at a later pass. A run that already used all three, or cannot take
one, is handed back the way a replay conflict is, saying why, so the repair
continuation moves the change onto the target and asks its developer to
reconcile it. A handback no single run can take up goes on the development
manager's docket. GitHub holds a candidate's merge only where a build from
before the direct merge asked for it with merging when ready on, or where the
entry was admitted to GitHub's own merge queue. Everything this paragraph says
about a merge the forge holds applies equally to a candidate GitHub would not
yet merge directly, with the wait counted from when the queue opened its pull
request at the head of the queue instead of from when a merge was asked for,
and with no merge to take back when it is withdrawn. While the forge holds a
candidate's merge, a check on the
candidate's pull request that ended without judging the change — cancelled by
its own time limit, out of time, or never started — is run again once, at once,
and the queue's pass says so on status and the dashboard. A re-run is recorded
with the candidate commit it was asked for on and counted only against that
commit, and one the forge would not make is recorded as refused, so it is never
read later as a re-run still to start. The queue runs a check again, withdraws
a merge, or hands a change back only on check results GitHub reports for the
candidate's own commit: results for any other commit of the pull request, or
naming no commit, are no evidence about the candidate, and the pass says it
ignored them. At every pass that
finds GitHub holding the merge, the queue also asks GitHub what the merge is
waiting on — whether the pull request can merge, its merge state, its reviews,
and how each check the branch rules require stands — and keeps the latest
answer on the entry with its time; status and the dashboard show it beside the
entry. A pass that cannot ask GitHub, because GitHub cannot be reached or its
certificate cannot be checked, keeps that failure instead, and the time until
GitHub can be asked again is not counted toward `triage.stuck_merge_age`. A
candidate's merge the forge drops, holds queued longer than
`triage.stuck_merge_age`, or can never make — because a required check failed
on it with no required check still running, or because such a check ended
without judging the change again after being run again, or could not be run
again, with nothing else still running — is withdrawn by the queue's own pass,
naming what GitHub last said the merge was waiting on or the check that
failed, and once the forge confirms the withdrawal the entry leaves
the queue and the change is handed back to its run, kept. Where a check
failed on it, on its pull request or on the merge commit GitHub's own merge queue
dropped it for, the development manager decides what follows. Where the merge was
dropped, held past the limit, or had a check that never judged it, and no check
was found failed, the run is stopped at its promotion with its approval
and approved commit kept, and the harness takes it up again from that commit
by itself in the next free developer slot, ahead of fresh work, admitting it
to the queue again; no fresh run of the item is started meanwhile. That limit counts from when the harness asked the forge
for the merge, which it does only once the entry reaches the head of the queue,
so time spent waiting behind other entries never counts toward it; the
withdrawal says how long the forge held the merge and how long the entry was in
the queue before that. An entry that has left the queue holds up nothing behind
it: if its run cannot be told, the pass says so, works the entries behind it,
and tries again on the next pass.

A required check GitHub has not started 20 minutes after the merge was asked
for, or after the pull request was opened where GitHub would not yet merge it
directly and no merge was asked for (or half of `triage.stuck_merge_age`, if that is shorter) — one GitHub
reports queued or expected, or one `execution.ci_checks.required` names that
GitHub reports nothing for at all — is asked of GitHub once more: the harness
runs the commit's workflow runs again, cancelling first a run stuck before it
started. The request is written down beside the queue with why, the entry
stays at the head of the queue, and `triage.stuck_merge_age` counts again from
the request. If GitHub has still not started the check when that limit passes
again, the merge is withdrawn and the change is handed back as a failure
outside the change: no repair attempt is charged, the checks it passed still
stand, no check failure is written against it, and the reason says so on
status and on the item. The same change withdrawn a second time — an earlier
entry of the same run, at the same approved head, whose queued merge the forge
confirmed withdrawn, or which was withdrawn because GitHub would not merge it
directly — is not handed back to its run to be admitted again: it is
set aside, kept on its branch, and put on the development manager's docket
saying how many times it was withdrawn. A repaired change carries a new
approved head, so a change handed back for a repair after a failed check is
handed back for a repair again if its check fails again; and an entry that left
the queue without a merge being withdrawn, such as a pull request closed
outside the queue, does not count.

While GitHub holds a candidate's merge, each pass reads the candidate's checks
on GitHub as well. A check that ended without judging the change is run again
as the paragraph above says, and what follows is about the checks that did
judge it. Where they fail only in tests the candidate does not touch —
every failure in GitHub's log is a named Go test, there are at most five, and
none is in a directory the candidate changes — the pass asks GitHub to run the
failing job once more on the same commit, writing the request down on the
entry first, so a restart never asks twice for one candidate. While that run
is asked for or going, a required check GitHub reports as failed does not
withdraw the entry, because that failure is the one being run again. If that run
passes, GitHub makes the merge and the entry lands. If it fails again, or the
failure was anything else, or GitHub will not run the job again, the entry is
withdrawn at once rather than after `triage.stuck_merge_age`, and the handback
names the failing tests and says whether the candidate touched them; a failure
in tests it does not touch is not put down to the change, and charges it
nothing.

The same goes for a candidate whose merge GitHub's own merge queue drops
because its checks failed on the merge commit the queue built. Running the
failed job again on that commit would not put the pull request back in GitHub's
queue, so where the failure is confined to tests the candidate does not touch,
the pass asks for the candidate's merge once more instead: GitHub builds a new
merge commit and runs its checks again. That request is written on the entry
first and made once per candidate; a second drop withdraws the entry, naming
the tests.

**Which queue an entry is in is chosen when it is admitted.** The harness runs
the queue itself on any forge. The forge's own merge queue is used only where
its adapter establishes, and the forge enforces before landing, everything the
harness's queue requires before landing — the combined commit it lands, the project's
configured checks bound to that commit, and an independent approval of it.
GitHub's queue does not today: its required checks are named rather than the
project's, and its required reviews approve a pull request's head rather than
the commit it lands. The mode chosen, and why, is recorded on the entry and
shown wherever the queue is.

**A target that lands changes only through the forge's own queue holds the
change rather than merging it**, because the forge would land a commit of its
own rather than the candidate the harness checked and reviewed, and merging the
old way would land work through the path the switch turned off. Before it
admits anything the harness reads the target branch's protection. Where that
protection requires GitHub's merge queue, or cannot be read:

- nothing is admitted to the queue and nothing is replayed or merged the old
  way;
- the run stops at its promotion with its approval standing — an integration
  stop outside the work, cause `merge-queue-held`, which charges nothing and
  counts toward no brake — and the item is blocked naming the setting: the
  branch rule that requires the forge's queue, or the protection read that
  failed and why;
- one report is filed for the queue when the condition is first found, and no
  further report until it has cleared and been found again; the condition is
  also kept beside the queue, where `yoyo status` and the dashboard show it. A
  requirement or a refused login is a person's to change; a forge that simply
  did not answer is the development manager's to watch;
- the harness never changes a repository setting.

A reading the run's own stop for a restart cut off — a move onto a new build,
or the process carrying the run being asked to stop — is not a reading that
failed, and holds nothing: the item is not blocked, no report is filed, and
nothing is kept beside the queue. The run is stopped for the restart like any
other, and the session that comes back takes it up, reads the protection again
and admits the change on that reading. The run is recorded at its integrating
step from the moment admission begins, so it is taken up at its promotion: its
checks and its review are not run again, and the development manager's request
to finish its merge is accepted, and is answered when the run is taken up. A
run that had already blocked its item just before a restart stopped it, as
builds before this one did on such a reading, has its item claimed again when it is taken up, whether by the session
that comes back or by a continuation the development manager asked for, and
until it is taken up it holds no developer slot.

A watching session looks at the held changes every five minutes. At the first
reading that finds the protection readable and the forge's queue not required,
it resumes each held run at its promotion, in the order they were held — which
is the order they were approved — through the same action as
`yoyo triage resume`, and each is admitted to the queue as any approved change
is; the intake hold and a full harness hold that taking up as they hold any
resumption. A change already admitted when the requirement appears is not
landed while it stands: its verified candidate waits with its checks and review kept, and a
target that moves meanwhile is drift as always.

**A queue whose own record is full holds the change the same way.** The queue's
record keeps every entry ever admitted to it and may grow to 16 MiB. An
admission that would take it past that, or a record already past it, stops the
run at its promotion with its approval and review standing, cause
`merge-queue-full`: a limit of the harness's own, so it charges no repair
attempt or review round and counts toward no brake. The same five-minute look
asks whether the record has room, starts nothing while it has none, and resumes
the change at its promotion once it has room or the switch is off.

With the switch off nothing of this applies, so a person can remove GitHub's
queue requirement from the branch's protection rules before turning the switch
on, and merging carries on as before in between.

**Turning the switch off admits nothing new and drains what is queued.** Each
entry lands in the mode it was admitted in; nothing is discarded, admitted
twice, or moved to another mode. A change the queue was holding because of the
forge's own queue is taken up at the next look and integrated the way changes
integrate with the switch off. A watching session works every queue that has
an entry in it whatever the switch says, and a restarted one carries on from the
queue's records.

**Moving an entry to the other mode is something a person asks for:**

```sh
yoyo queue transfer <entry> --mode harness|forge
```

Whatever the entry's current queue was asked for is withdrawn first, and the
withdrawal has to be confirmed: while the forge has not said it took a queued
merge back, the transfer moves nothing. The entry is then released, and the
change is admitted again in the other mode in the place it had, keeping the
released entry, its candidates, and its landing record as history. The new
entry has no candidate; it is built, checked and reviewed from nothing. A
transfer interrupted part-way is finished by asking again.

**Pushing a candidate.** A push of the candidate branch that fails without the
remote refusing it — cut off by a restart onto a new build, timed out, exiting
with nothing printed, or failing to reach the remote at all, such as a host
that could not be looked up, a dropped connection or a server error — is not
read as a refusal: the next pass looks at the candidate branch, records the
push made where it arrived, and asks for it again where it did not, so nothing
is pushed twice. A push the remote does refuse, which Git reports by naming the
branch as rejected, hands that one entry back to its run, with the refusal in its words, for the
development manager to decide on, and the queue goes on to the entries behind
it.

Where GitHub's required checks stand in for a candidate's full check, the
candidate is also pushed, and its pull request opened, while it is verified,
so GitHub can start its checks. A step of that push that cannot reach GitHub —
reading the candidate branch, returning the pull request to draft, the push,
or opening the pull request — is waited out on the same growing pauses as the
landing's steps, starting at a second and never more than half an hour apart:
the entry is not handed back or refused, the queue's pass ends waiting rather
than stopped, and `yoyo status` and the dashboard say the merge queue is
waiting for GitHub to be reachable again and when it next tries, in your
local time. A pass before that try is due asks GitHub nothing, and the pass
after GitHub answers carries on from the checks already run. A push the remote
refuses there stops the queue's pass with the refusal in its words, as before,
and is not waited out.

**Confirming a merge GitHub reports.** Once GitHub says a candidate's pull
request merged, the queue fetches the target from the remote and confirms the
landing by the target holding the candidate. A fetch that fails, is cut short,
or meets a target another merge moved a moment earlier is made again, up to
three times in the pass. One that still fails stops nothing: where GitHub could
not be reached it is waited out like any other step that cannot reach GitHub,
and otherwise the pass ends waiting, saying the fetch failed and why, and the
next pass fetches again. Only a target that was fetched and read, and does not
hold the candidate, stops the queue, and the stop says so. The queue's record
of its recent passes keeps a stop's whole reason, so the reason is never cut
part way through.

**An entry the queue stopped on** is taken up again, or handed back, with a
command rather than by editing records:

```sh
yoyo queue retry <entry> --reason "<why>"
yoyo queue hand-back <entry> --reason "<why>"
```

`retry` sets the stopped promotion attempt aside with the reason, and the next
pass begins a fresh one on the same checked and reviewed candidate where it
still stands. It refuses where something the queue asked the forge for could
still land the change, and leaves a request with no recorded answer to the next
pass, which looks at what it did first. `hand-back` withdraws whatever the queue
asked the forge for, as a transfer does, and ends the entry's turn with its
change kept on its run for the development manager, so the entries behind it go
on. Before it hands the change back, it looks for it on the target: where the
target carries the approved head, or the run's own pull request reads as merged
with the approved head as its head and its merge commit is on the target — a
change merged by hand while the queue was stopped on it — the entry leaves the
queue as landed instead, the run ends landed, and its work item is settled as
after any landing, with nothing asked of the development manager. The target is
first brought up to date from the remote, and the change counts as on it however
many merges have landed above it since; where your local copy of the target
cannot be moved onto the remote's, such as for uncommitted work in your
checkout, the remote's target as fetched is read instead. Where the
target does not show the change, the hand-back's reason says what was found,
such as a pull request that reads as merged with nothing of it on the target.
A hand-back whose work item is already closed leaves the item closed and says
so in a note, without stopping the run or asking anything; status says the
change was given to nobody.

The development manager can release the entry at the head of a queue herself,
from her conversation, whatever stopped it there: a push the remote refused, a
push cut off before it was answered, an approved commit already on the target
branch, or a candidate that could not be built. Her `queue` action names the
entry and the item it is for, and either hands the entry back to that item, as
`hand-back` does, or, where the target branch already holds the entry's approved
commit, records it as landed outside the queue: the run records the change as
integrated, and the item is settled as its run's claim says. Either way the
queue entry and the work item both say who released it and why, and the next
pass goes on to the entry behind it. Only the head is released, because only the
head holds the others back, and the release is refused while anything the queue
asked the forge for could still land the change. `yoyo status` shows an entry
released as landed as landed outside the queue, with who released it and why.
Where the change is on the target branch in a commit other than its approved
one, such as a squash merge or another entry's merge, her `landed` answer names
that commit by its full id, and is refused only where the target branch does not
contain it.

One kind of entry can stop every pass without being the head `yoyo status`
names: one whose landing or hand-back the queue recorded but cannot finish, such
as an entry that landed in another entry's merge and whose record will not take
that, and the fix for the stop can be the head, queued behind it. Her
`set-aside`, or her `landed` answer with a commit, is taken for such an entry
wherever it stands. It writes only her record on the queue's entry, with who
decided it, why, and the commit where she named one: the queue then builds,
lands, records and hands back nothing more for it, its run and its work item are
left as they stand for her, and the next pass goes on with nobody else acting.
`yoyo status` and the dashboard show the entry as landed at that commit or set
aside, with who decided it and why.

Her third answer, `set-aside`, is for an entry that cannot be handed back
whatever the cause, such as a run whose own record refuses what a hand-back
writes. It writes only the queue's record of the entry and never the run's: the
run keeps its approved commit, its checks and its approval as they stand, and
comes to her docket as an entry of its own naming that commit, kept under the
run's name as a stopped run's entry is. An earlier stop of the same run stays a
separate entry beside it, and a decision on either stays with the one it was
made on. The work item gets a note saying who set the entry aside and why. It is refused for an entry that
is not the head, one the queue does not have, and one whose approved commit the
target already holds, which is recorded as landed instead. `yoyo status` and the
dashboard show the entry as set aside, with who set it aside and why.

Once whatever stopped it is fixed, her `readmit` answer, naming the entry she
set aside, puts the same approved commit back in the queue as a new entry
behind everything already waiting. Nothing is redone and nothing is charged to
the run: the queue builds, checks and reviews the new entry's candidate as it
does every entry's, the run's record is made to name the new entry, the work
item gets a note saying who put it back and why, and the run leaves her docket.
It is refused for an entry that was not set aside, one whose run has moved on
from that commit, one whose change the target already carries, and, while epic
mode is on, one whose item may not go on, such as a piece a role stopped since: the
refusal names the item and who stopped it and why, and the change is kept; asking
again for a change already put back names the entry that holds it, and is
refused, naming that entry, once it has landed or left the queue; one she set
aside too is put back by naming it.

**Who works the queues.** A `yoyo work` session works every queue with an entry
in it beside its pulls, one pass per queue at a time, each in its own
goroutine, and never inside a developer slot. A queue is worked by one process
at a time: each step takes the queue's own worker lease, which is not the
promotion lease, so a second session finds the queue taken and leaves it. Queues
for different target branches move independently. A pass ends on its own — when
nothing can move, when what is left waits on the operator, a provider or the
forge, or when it stops on something that needs a look. A pass that ends
waiting goes round again by itself a minute later, without waiting for the
session's next pull, so a merge the forge makes is noticed within a few minutes
however long the session's pulls take while the tracker is slow. While the
state is being moved to the new home it does not go round again, and the
session's first pull after the move works the queue. Recording a
landing on its work item may take at most a minute; where the tracker has not
answered by then, the queue goes on to the next entry and records the work item
at a later pass, so a slow tracker never holds the next candidate. Each time a
candidate's checks begin, the queue writes beside itself how long it waited
since its last landing — from the forge's own merge time where the forge gave
one — so the queue's weekly figures can count it. A session draining to restart
into a new build stops its passes going round and waits for them like its
recurring firings. From the moment the move falls due, no queue starts a new
check stage, and nothing is checked ahead of a candidate, so the move's wait
always ends. Past the drain bound no pass starts, and none starts a review
either. A pass whose candidate's checks are running when the move falls due is
let finish them, each check to its own end or its configured `check_timeout`,
whichever comes first, however far past the drain bound that is: the move never
cuts a queue check off, and the session restarts once they have ended. Every
other pass is given thirty seconds at the restart to end the step it is in,
which ends it waiting, and is stopped only after that. A pass its session stops part-way through a step is
recorded as waiting on the next pass, never as stopped: whatever the stopped
step then failed on, such as reading where the target stands, says nothing about
the queue. A move never stops a stage part-way, and a free developer slot
does not end the wait on a queue check: the old build fills it, as it does while
a run's own check is waited for; but a session stopped by hand, or restarted by the
supervisor once it is past its limit for winding down, can still stop one. A
stage stopped part-way keeps the checks that had already passed, as long as the
candidate's commit and its list of checks are unchanged, and the session that
comes back runs only the others, the one cut off included; the cut-off check is
recorded as cut off, not as a failure, and nothing is charged for it. Where
the record of the stopped attempt cannot say which checks passed on that
candidate, every check runs again and the candidate's record says why. A check
stage the queue did not start because a move was due is run by the session that
comes back. While the session waits, its
line names the queue, the candidate's generation, the check, and the latest
moment that check can run to. A candidate's checks and review write to that
candidate's own event stream under the product's merge queues.

**What you can see.** `yoyo status` prints each queue under the four lines, and
the dashboard has a section for them, both from the shared read model: each
entry in the order it is worked, named by its work item's identifier and title,
with its queue mode, where it stands — waiting, verifying, failed, waiting on the
target, verified, landing, waiting for GitHub to be ready to merge it, merging,
merging but held by GitHub, uncertain, landed, handed back, or
released — and why, and what the queue's last pass found. A change the queue sent
back names who was given it and when, as the queue recorded it. Only a landing the
queue confirmed on the target reads as landed: an approval, or a candidate that
passed its checks and review, never does. A merge asked of GitHub reads as
merging until GitHub reports the pull request merged and the target holds it, and
nothing records the change as landed before that; a move of the local target
whose outcome nothing has established reads as uncertain.

Each entry the queue has not finished with also says what the queue is doing
with it now — which check is running, its review, landing, waiting on GitHub —
and the time that step began. One step may run for a bounded time before the
entry is shown as a problem for the development manager to move:

```yaml
execution:
  merge_queue_step_overdue_after: 2h   # the default
```

Past it, the entry is on the attention line, in the problems list, and in the
factory health check as a `merge-queue-overdue` entry naming what it waits on.
A merge GitHub holds, or a candidate it is not ready to merge, whose required
checks all ended with one not passing,
cancelled included, is shown so at once, whatever the bound, because GitHub
will not make it by itself. Only the entry the queue is working, or the head of
the queue waiting for its candidate, is judged: the changes behind it wait on
it. Zero takes the default, and a negative value is refused. The key decides
only when an entry is said to be stuck; the queue does exactly what it did
before.

**How many code changes share a candidate.** The queue may put several
approved code changes in one candidate
([which entries share a candidate](../../designs/merge-queue-design.md#5-which-entries-share-a-candidate)):

```yaml
execution:
  merge_queue_code_batch: 4   # the default; a whole number from 1 to 8
```

The queue chooses the first entry exactly as the order above says, then adds
further waiting code entries in the order it would choose them next, until the
candidate holds this many. An entry waits for a later candidate when it is a
document, changes a file an entry already in the candidate changes, would take
the candidate past the reviewer's limit on a change (`review_limits`), has a
work item that depends on the item of an entry not yet landed, is held for a
returned change, or has files that cannot be read; and, where the first entry is
priority 0 code, when it is not priority 0 code too. A code entry brought up to
date after a conflict still takes its candidate alone. The record of each
choice names every entry chosen and each one passed over with its reason. With
1 the queue takes one code change at a time, as it did before the key existed.
The default and the bounds are held in the harness; a value outside them,
zero included, refuses the configuration. The entries chosen are applied in
order on the target as one candidate commit. An entry whose change no longer
merges onto the target is handed back exactly as it would be alone, and the
rest are built without it. The candidate runs every check any of its entries
would run alone, and one independent review judges each entry against its own
work item. When it lands, every entry is recorded as landed by the one merge,
with the entries landed beside it, and each entry's run and work item are told;
the cost of the checks and the review is shared equally between the entries'
runs. Where the candidate lands through a pull request, the pull request names
each entry and its work item. A candidate never lands with an entry that left
the queue after it was built — superseded, withdrawn, or newly held — but is
built again without it, and nothing is charged.

A review that refuses named entries hands back only those, and the rest are
built again together as the next candidate, checked and reviewed afresh. A
candidate of several entries that fails a check, after the reruns any check is
given, or that changes protected paths, or that its review refuses as a whole,
is cut in two in its order, the first part taking the larger half. Each part is
built on the target as it stands at its turn and checked and reviewed afresh; a
part that passes lands, and a part that fails is cut again. Only an entry that
fails on a candidate of its own is handed back with a repair charged; the
entries of parts that pass are charged nothing. The parts take the next
candidates ahead of everything but priority 0 code and a code entry brought up
to date after a conflict, and a part never takes a new entry. The split is
written down before the first part is built, so after a restart the queue goes
on from the next part; a split whose record cannot be read leaves its entries
waiting in the order with nothing charged, and the next choice says so. `yoyo
status` and the dashboard show each entry's part, the candidate it came from
and why that one was split, the parts still to try, and the queue's figures for
the last day: entries per landed candidate, splits, and failures that did not
repeat on any part.

`execution.merge_queue`, `execution.merge_queue_step_overdue_after` and
`execution.merge_queue_code_batch` are configuration keys, so a running part of
the product on a build from before any of them refuses a file that carries it;
restart the product after upgrading and before setting them.
