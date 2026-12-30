---
id: causes-and-refusals
kind: guide
title: Causes outside the work, and refused decisions
covers:
    - internal/runstate
    - internal/orchestrator
    - internal/triage
checked_at: 50903404e3f296aea6d8fd7e66dca667fc3921e6
built: built
parent: stopped-runs
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-26T07:25:29.838672Z
    reason: The sweep for runs recorded as merged now records a run whose change never reached the target branch, but whose work a later run's landed change carried, as replaced (runstate.MergeReplacement). Such a run is no longer counted as merged and no longer keeps its publication on the development manager's list. The guide said every run carrying a merge disagreement is listed; that now holds only while no replacement answers it. The provider usage limit cause is described without its stored name because the word check refuses that name as a coined term.
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-26T07:25:29.838672Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 104, for document-104.1 under the automatic approval policy
---
# Causes outside the work, and refused decisions

Part of: overview > stopped-runs

This guide is for a development manager deciding what to do about a stopped
run, and for an operator reading why a stop charged nothing or why a decision
was not carried out. It answers two questions: which stops were caused by
something outside the work, and what that does to the item's repair attempts
and review rounds; and why the harness refused to carry out a repair, re-run
or merge re-arm that was recorded, and what would let it go ahead. The limits
themselves are in [what stops a run](what-stops-a-run.md).

## Causes outside the work

Every terminal run that did not land records one `stop_class`. This extends the
existing vocabulary of stop names: specific clocks and budget bounds have their own
names, and the causes outside the work below are converted into the same field.
The refusal record still decides accounting; a stop class grants nothing.
A settled provider silence keeps `provider-idle`, and a settled invocation time
limit keeps `provider-budget`, rather than losing that cause to `process-vanished`.
An older record with no class reads as `unknown`; no reader reconstructs it from
prose. Context size refusals use `context-bound`, durable state size refusals
`state-bound`, durable event size refusals `event-bound`, and a change too large
for the reviewer's copy `review-bound`. The configured integration policy
can end a successful run before promotion,
recorded as `integration-policy`. Other step and scope refusals keep their existing
names.

Four more classes name stops outside the work that are not refusals of a round.
`lost-races` is an approved change that lost the race for its target branch as
many times as a run may before giving its developer slot back. `review-budget`
is the reviewer's session running past its total time with nothing to continue
from. `forge-queue-required` is a direct merge the forge refused because the
target branch's protection requires the forge's own merge queue; the publishing
failure and the item's blocker name that setting, and a re-arm or a settled
publication clears it as it clears `publish`. `base-failing` is failing tests
the change did not touch that fail again and also fail on the base commit the
change was built on: the change is kept and not integrated, no repair attempt is
spent, the item is blocked naming the base commit and each test, and one warning
report for the development manager names each test and the base commit
([naming a failed check's failing tests](../configuration/runs.md#naming-a-failed-checks-failing-tests)). The failure-storm brake leaves all four out of its count, with
`check-time-limit`, `check-stage-bound`, `check-timeout`, `no-check-ran`, and the
other causes in this section (`runstate.StopKeptOutOfHold`); `integration-budget`
and `provider-budget` still count.

A `recovery-window` or `publish` stop is outside the work when the last place
the run waited was the forge, a tracker write, or catching the local target
branch up onto the remote's, and its retries there ran out; so is a
`recovery-window` stop whose retries ran out at the AI provider. The
failure-storm brake leaves such a stop out of its count, and it charges no
repair attempt or review round (`runstate.StopKeptOutOfHoldAfter`). A
`recovery-window` stop whose retries ran out anywhere else is charged and
counted; a `publish` stop whose retries did not run out charges nothing but is
counted. A target branch that would not catch up is `diverged-target`, below,
and a replay that conflicted is about the work.

Each stop also writes one entry in the run record's `stops` list, oldest
first: the attempt that stopped it, the stop time, the step, the candidate
commit, whether the change is kept, the evidence the run carried (its failure
or blocker, the failing check and its output, the reviewer's summary and
findings, including those of a review a later failing check or refused path
came after, and how
the AI provider's part ended), and one of three causes. A stop is `outside` the
work when its class is one the hold leaves out, one `runstate.StopSideOf`
puts outside the work, which adds the harness's own failures around the run,
or one the harness does not recognise, which the entry marks as unrecognised;
`uncertain` when the run recorded that its change may have merged and nothing
confirmed it; and `work` otherwise. Only a stop about the work is marked charged
against the item's repair attempts and review rounds. The failure-storm brake
reads the class, not this cause, so it still counts the harness's own failures
and an unrecognised class, which charge nothing (stopped-run recovery, step 1). The store
writes the list as the record is saved (`internal/runstate/runstop.go`) and
keeps the stored entries whatever a later save carries, so nothing after the
stop changes its cause; a run picked up again and stopped again gets a second
entry. The development manager's list entry for a stopped run carries its
current stop.

Each stop also records what failed, under `what_failed`, in four parts: the
stop reason; the step the run was at; the failing tests with their files where
the project's reading named them, otherwise the failing check by its command,
otherwise the kind of provider error (the harness stopping the provider, or the
environment's refusal by its cause), or `none` where nothing of those failed,
as for a stop somebody asked for; and the item. Two stops are the same failure
when all four parts match, and nothing else is compared, so a check that fails
again with different output is the same failure
(`runstate.SameFailure`). A stop written before these parts were recorded
carries none, still reads, and is the same failure as no other stop. A
repair, re-run or continue already carried out twice on the same failure of
the item is refused a third time, naming the two earlier stops
([naming the stop a decision answers](../conversation/deciding-stopped-work.md#naming-the-stop-a-decision-answers)).

A stop she has to decide is also marked `listed` as it is written, and the
mark is never changed afterwards. That is a stop of a run that escalated or
died before it took its item, whatever was kept; of a run she stopped herself,
whose stop carries her request (who asked, when, why, and the item doing its
work instead where she named one), written by the run's worker in the same
write; of a re-run the harness started from her decision, whose record names
the stopped run it answers, that ended failed or out of time with no blocker
and nothing integrated; of a run that ended carrying a blocker; or, where the
stop says the change was kept, of a run that died in its own process, was
stopped unfinished at its checks, or was cancelled holding its item. A document
run not yet handed to her and a run bringing in an outside file are never
marked (`runstate.State.StopGoesOnTheList`). No stop of a run that has a
run record gets a line on her list any more, whether it ended stopped or
cancelled or was a decided re-run that ended with no blocker: each is listed
from the run's record, and a stop she asked for gets only her decision written
beside it, and only where her list shows that stop. A document run handed to
her, or whose pull request is still open, gets no line either. The one line
still written as a run ends is for a run that landed with environments still
to be checked, which is not a stop. Lines written before then are kept and
still read where no run record shows the stop. Where the harness
declines to continue a stop itself, after a stall or at its checks, it writes
the refusal on the run and the stop stays open on her list, now as hers to
decide. Where a sweep settles a run that had already ended, or the merge queue
hands back a run that had already ended failed or cancelled, with a blocker,
and the stop it ended on is not on her list, a fresh stop carrying the blocker
is recorded, dated then, so the store marks it; the earlier stop keeps its own
time, and the run keeps the status it recorded. The index of run records names every run keeping
a marked stop that is not settled for good, and a later stop names the run
again (a stop is settled for good once the harness has closed it in a way that
ends it: a merge it confirmed, the item found closed, or the stop left by a
stall it continued); every run whose record says its publication is unfinished or
carries a merge disagreement that no replacement has answered (a run whose change
never reached the target branch, but whose work a later run's landed change
carried, is recorded as replaced, is no longer counted as merged, and leaves her
list); and every document run handed to her, or whose
pull request is still open, until its publication finishes or is handed back
to its owner. Her list reads those runs as well as the runs its lines name, so
each is listed from the run's record even with no line, a document run where
it was handed to her, or where its pull request is open and a later attempt of
the document is the latest, a later run has landed the document, or it has
stood stopped past `triage.stuck_merge_age`; the index alone tells whether a
later attempt is the latest or has landed. Stops written before
the mark existed carry none and are listed only through their lines, and so are
re-runs started before their records named the stopped run.

When the harness continues a run whose AI session went silent or ran out of
its total budget, it clears the run's stop reason with the failure. Older
builds left the reason on the run, so a run they continued that then finished
approved or landed was recorded as stopped once more, at the moment it
finished, under the stall's reason, and that stop was listed open for her.
Every build of her list closes such an entry itself, with the decision
`continued after a stall` and a reason, kept on the run's own record, saying
the run did not stop there and which continuation answered it
(`runstate.State.StopLeftByStallContinuation`,
`internal/orchestrator/docketcontinuedstall.go`). It closes only a stop that is
the run's latest, carries the same reason as the stall before it, and follows
the harness's own continuation of that stall, on a run that succeeded with no
blocker. A second stall, or any other latest stop, stays open, and an entry
closed once is passed over, so building the list again changes nothing.

The set of causes outside the work currently has twenty-seven values. A named cause alone does not forgive a
round: normally the settlement must also find an empty delivery. With a change
present it spends as an ordinary round does. The provider usage limit cause,
`check-stage-bound`, `check-time-limit`, `no-check-ran`, `install-unavailable`, `install-never-worked`, `git-lock-held`, `environments-missing`, and `machine-could-not-start-programs` are the exceptions: they stopped before judgment, so they
settle without treating the preserved change as delivery. A round charged by a
previous process is not returned by this process; a return that could not be
written is reported explicitly. These causes are classifications, not twenty-seven
more timers. Stops keep what remains of the branch and checkout; the table says
when a usable checkout may never have existed.

| Cause | What stopped work | Ending and accounting |
| --- | --- | --- |
| `handback-missing-change` | A continuation was handed a checkout holding none of the change. | Blocks and fails; an empty delivery returns this process's round and consumed grant where owed. |
| `dirty-primary` | Unowned changes in the primary checkout prevented creating or using the required repository state. | Fails before that operation; empty delivery refunds where owed. A new checkout may not exist. |
| `worktree-checkout-killed` | The harness's checkout budget killed Git before creation finished. | Fails before a developer runs; nothing of the work was spent, and a consumed grant is returned where owed. No usable checkout is promised. |
| `sandbox-spawn-failure` | The provider or the developer's execution probe could not start inside the sandbox. | Fails; an empty round returns the owed round/grant. A probe that ran and failed is not this cause. |
| `stale-binary-dispatch` | Dispatch used an older harness than the decision relied on. | Vocabulary reserved for the cause; no code currently records it. It must not be inferred from a run's age. |
| `transport-failure` | An approved integration was stopped by an unanswered tracker, Git, forge, or network operation. | Failed integration can resume under its retained approval; accounting for the transport failure uses the normal empty-delivery rule. Recovery at supported boundaries is tried first. |
| `process-vanished` | No live lease holder, no ending, and no continuation before the park's grace elapsed, and the run's last write was not a refusal. Also a run the maintenance pass was carrying on with no process behind it, on any of its three paths (after a usage limit's wait has passed, to bring a queued change up to date with its target, or to repair it for feedback on its pull request), whose continuation came back three times in a row (`runstate.MaxUnrecordedContinuations`) without taking the run up, such as when its item gained a dependency after the run started. Each of those endings is counted on the run's record, and a continuation that takes the run up, or any other write to the run, starts the count again. The stop names what the pass tried, how many times, and what came back; while the count stands, `yoyo status` says the run is not being worked on, and the run does not hold back ready work that shares its files. | Sweep fails the run without judging it; an empty delivery returns the unspent grant, and existing judgment stays spent. |
| The provider usage limit cause | The provider reset or next probe would exceed the remaining maximum pause. | Cancelled, claim returned; owed current round and grant returned regardless of preserved diff. |
| `replay-killed` | Git's replay was stopped on cancellation, or on time after the harness's three retries, and the original branch was restored. | Failed integration with approval retained; no conflict is invented from an interrupted rebase. Normal empty-delivery accounting. |
| `diverged-target` | Local and remote target histories disagree, or unowned primary state prevents fast-forward. | Integration stops with approval retained until the target can be reconciled. Normal empty-delivery accounting. |
| `remote-auth-refused` | SSH or forge refused or lacked the required credential. | Integration stops with approval retained; no transport backoff on a credential refusal. A person renews the credential where it lapsed; the harness asks GitHub again with the same identity at its regular look at held work, never on a clock, and resumes the run at its promotion the first time GitHub answers, with no role deciding and no repair or re-run spent. A machine that cannot name its user and a GitHub command line tool that is not logged in are read the same way, and a decided re-run or repair refused for these causes is asked again once GitHub answers. A run whose branch or checkout is gone is not taken up and is left for the development manager. Normal empty-delivery accounting. |
| `queued-head-behind` | A queued merge fell behind its target and failed checks outside the change. | Sweep withdraws the queued merge and resumes promotion, replaying and earning fresh checks/review on the new base. It is not a finding against the old change. The update is hosted by the sweep's or forge check's own process; if a restart onto a new build or that process's time limit ends it part-way through the checks or review, the next sweep or forge check carries the update on from that step, keeping checks that already passed and charging no repair attempt. A continuation that comes back without taking the run up is counted on the run, and the third in a row stops it as `process-vanished`, its branch and worktree kept and the stoppage docketed for the development manager. |
| `person-merge-behind` | The target moved past a pull request waiting for a person to merge it. | The forge check withdraws the request's merge authority and resumes promotion, replaying and earning fresh checks/review on the new base before pushing to the same request. It is not a finding against the change; a replay conflict is a round under its own limit of three, not a repair attempt. Like `queued-head-behind`, an update whose hosting process ends part-way through is carried on by the next forge check from the step it reached. |
| `merge-queue-behind` | The target moved while an approved change waited in the harness's merge queue, and the change no longer merged onto it. | Each of the first three times, the queue hands the change back to its own run for one of the run's reconciliation attempts instead of stopping it: the run is put back live at its developer attempt, the reconciling sweep hosts it, a new developer session reconciles the conflict on top of the target, and the change earns its checks again and rejoins the queue by itself. Where the harness finds every file outside the conflicting ones exactly as Git's own merge of the approved head leaves it, the change rejoins with no review of its own, and the queue's review of its candidate, by a reviewer who wrote none of it and is shown each conflict and how it was resolved, is its one review; any other resolution is reviewed before it rejoins. No repair attempt and no fresh run is spent, and the item is told rather than blocked. A later failing check or review goes round the repair loop as any run's does. A fourth conflict, or a run that cannot take the attempt, is handed back as before, and the stop says why it got no attempt. Before the attempt the change waits, for at most two hours from the hand-back, for changes ahead of it in the queue that touch its conflicting files; a change that then merges again rejoins the queue with its approved head and no attempt is used. While every developer slot is taken the hand-back waits for a later queue pass, and the next slot to free is left for it. The same cause is recorded where a configured check, the queue's own or one GitHub requires, failed on the change merged onto the target while the target alone passed it at the candidate's base: once in a run, the hand-back puts the run back live at its developer attempt instead of stopping it, the change is moved onto the target, and the developer session that wrote it is given the failing check, its failing tests and the end of its output (`queue_check_catch_up` on the run's record). No repair attempt and no fresh run is spent; the change earns its checks and review again and rejoins the queue by itself, and the item is told, naming the check and tests. A second such hand-back, or a run that cannot take the attempt, is handed back for repair as before, saying why it got none. |
| `check-stage-bound` | All checks together reached the load-scaled stage limit without a verdict. | Timed out; owed current round/grant returned regardless of diff, with at most two reruns of the checks per candidate, shared with `check-time-limit`. |
| `check-time-limit` | One check reached its own load-scaled limit without a verdict. | Timed out, the check unfinished; owed current round/grant returned regardless of diff. The checks are run again within the bounds shared with `check-stage-bound`: two reruns per candidate, within three times the check's limit; once spent, the development manager decides and the record says the cause is unresolved. |
| `developer-settings-not-applied` | A resumed run's developer provider did not apply the sandbox, the notes guard, or the settings that keep personal configuration out. | Recorded on the run before any developer is relaunched; nothing ran, nothing is charged, and the run stays as it was, resumable once the hold on the provider lifts. A fresh dispatch refused the same way has no run to record it on; see the developer settings check in [what stops a run](what-stops-a-run.md#before-a-run-and-after-it). |
| `merge-queue-held` | With `execution.merge_queue` on, the target branch's protection requires the forge's own merge queue, or could not be read, so the approved change could not be admitted. | Integration stops with approval retained, item blocked naming the setting; nothing is admitted, replayed, or merged, and nothing is charged. One report per condition. The harness resumes the change at its promotion once the requirement is gone or the switch is off. A reading the run's own stop for a restart cut off is not this cause: the run is stopped for the restart, its item is not blocked, and it reads again when it is taken up. |
| `merge-queue-full` | With `execution.merge_queue` on, the merge queue's own record is, or would be, over the 16 MiB limit the harness sets for it, so the approved change could not be admitted. | Integration stops with approval and review retained; nothing is admitted, replayed, or merged, nothing is charged, and the failure-storm brake leaves it out. No retry is started while the record has no room; the harness's regular look at held changes takes it up at its promotion once the record has room or the switch is off. |
| `merge-queue-released` | The harness's merge queue let an approved change go without landing it, for something that says nothing about the change: the forge held its merge queued past `triage.stuck_merge_age`, dropped it, or could not run a check on its candidate, and no check was found failed on it. | Integration stops with approval, passed checks and the approved commit kept; nothing is handed to a developer and nothing is charged. The harness resumes the run at its promotion by itself in the next free developer slot, ahead of fresh work, and the kept commit is admitted to the queue again, where its candidate is checked and reviewed on the target as it then stands. Until then the run holds the item: a fresh run of it is refused unless the development manager decides a re-run, or the repository is asked and the branch is gone, which leaves nothing to resume. A candidate whose checks failed, on its pull request or on the merge commit GitHub's own merge queue dropped it for, is not this cause, even where GitHub did not answer the withdrawal at first or the process stopped part-way, because the withdrawal records that the development manager decides next: its release is handed back as a failure for the development manager to decide on. |
| `no-check-ran` | Every configured check could not run, whether it said so itself or the machine refused to start its tool, so nothing verified the change. | Fails before review with the item blocked naming each check and its reason, branch and worktree kept, and the stoppage docketed for the development manager; owed current round/grant returned regardless of diff, no repair attempt spent. The session that started it starts no new work for `execution.usage_limit_unknown_reset_pause`, then starts one run, and nothing beside it until it ends, to find out whether the checks can run. |
| `machine-could-not-start-programs` | A check kept failing because the machine had no room to start programs, past 15 minutes of waiting or three reruns on the same commit ([a check the machine failed](../checks-and-review-limits.md#a-check-the-machine-failed)). | Fails before review with the item blocked naming the check and what the machine showed, branch and worktree kept, and the stoppage docketed for the development manager; owed current round/grant returned regardless of diff, no repair attempt spent. |
| `install-unavailable` | A declared install step failed on dependency files unchanged from the run's starting target that the same step has installed on this machine before, most likely because the network or the package registry could not be reached, and failed again on each of three tries five minutes apart. | Fails with the item blocked naming the step, how many times it was tried, and the end of its output; branch and worktree kept, and the stoppage docketed for the development manager; owed current round/grant returned regardless of diff, no repair attempt spent. While it waits between tries the run stays in flight, and the status line and dashboard name the step and the local time of the next try. |
| `install-never-worked` | A declared install step failed on dependency files unchanged from the run's starting target that no run on this machine has ever installed, so the step as declared or the machine is wrong rather than the change. | Fails before any developer turn with the item blocked naming the step and the end of its output; not tried again; branch and worktree kept, and the stoppage docketed for the development manager; no repair attempt spent. |
| `environments-missing` | None of the environments the work item's `Environments:` line names was usable: each one's check, run after the worktree was made and its due install steps ran and before the developer's turn, failed or did not finish within its `time_limit` (`docs/designs/checking-a-run-environment.md`). | Fails before any developer turn with the item blocked naming each environment, the criteria it blocks, and the end of its check's output, and for a `machine` environment quoting its `how_to_install` and saying a person has to run it on this machine; the harness never runs that text. Branch and worktree kept, and the stoppage docketed for the development manager; no developer or repair attempt spent. Where some environments pass, the run goes on instead, and each that did not is recorded under `environments` on the run as still to be checked; when that run's change lands, its item stays open and parked, and the run goes on the development manager's list for her to decide a re-run that checks only those environments ([environments](../configuration/check-environment.md#a-change-that-lands-with-environments-still-to-be-checked)). |
| `git-lock-held` | Before writing to a run's own checkout — committing, moving the change onto its target, or replaying it — the harness found a Git lock file such as `index.lock` in the checkout's own Git directory, and either a live process was using it or the harness could not find out whether one was. A lock no live process has open, with no Git process working in the checkout (asked of `lsof`), is removed instead and stops nothing. | Fails with the lock left exactly where it was and the reason naming the file and the process using it, or what could not be asked; branch and worktree kept. Owed current round and grant returned regardless of diff, no repair attempt spent. Every lock the harness looked at, removed or left alone, is listed with why under `git_locks` on the run's record. Only the checkout's own locks are looked at: those in the repository's shared Git directory are left to whoever holds them. |
| `earlier-attempt-running` | A developer or review attempt of the run, launched by a process that no longer holds the run, could not be shown to have stopped when the run was taken up again. An attempt still running then is first ended with everything it started, because nothing is reading it, and settled as interrupted; this cause is what is left when that did not work, such as a process the harness may not signal or one on another machine, after two minutes of waiting. | Fails with the attempt and why its stop could not be confirmed, launching nothing beside it; branch, worktree and the attempt's provider session kept. Where the attempt left running was an earlier round's, as when a decided repair is taken up, nothing of the round ran, so the owed round and grant are returned regardless of diff and no repair attempt is spent; otherwise the settle judges the worktree as for any cause. |

## Decisions the harness refuses to carry out

These refusals act before the harness carries out a recorded repair, re-run, or
merge re-arm. They do not end a new developer run. The refusal keeps its own
words on the item's triage record and notes and on the development manager's
docket. It is delivered once as a new stoppage, including when she has already
been shown the original stopped run. No later pull retries that decision until
she changes it. There is no retry interval for these causes and no configuration
can make the same decision retry them.

The exact note owed to the item is saved with the refusal. A tracker that cannot
take the note leaves it pending for later pulls, which retry the note alone and
check for an append that already landed before writing it again. A new decision
or a cleared finding does not discard a pending note.

| Recorded cause | What the harness found | What can move it |
| --- | --- | --- |
| `worktree-gone` | The preserved checkout was retired or is missing, or the run recorded none to continue. | A re-run, which starts from the change on the run's branch where that branch is still there and from the target branch where it is not, or an escalation about the change that was lost. |
| `branch-gone` | The stopped run's branch was checked and is missing. | A re-run or an escalation; a repair cannot continue the deleted branch. |
| `head-moved` | The checkout's HEAD differs from the commit the harness recorded. | A re-run or an escalation about what changed; the harness does not reset it to get past the refusal. |
| `decision-superseded` | The durable decision is no longer the repair or re-run being attempted. | Carry out the current decision; record a new one if a further attempt is intended. |
| `decision-missing` | No durable decision authorizes the requested repair or re-run, including a grant made before decisions were recorded. | The development manager records it again, with an override where its budget requires one, or escalates. |
| `stoppage-missing` | The action needs a stopped run or a docketed stoppage that its records do not hold. | A re-run of a recorded run that can take it, or an escalation; the refusal names the applicable run and decision. |
| `publication-unmakeable` | The publication cannot describe a merge a re-arm can make, reported as `UnrearmablePublicationError`. | A re-run or an escalation; no later merge request of the same decision can repair the record. |
| `no-longer-applies` | A repair, a re-run, or a request to finish a merge through `run.recover`, about a stopped run, no longer applies in four cases. (1) The item is closed and its work is settled: the run itself merged and its publication completed, a later run of the item merged into the same target with no newer publication still unsettled, the development manager recorded a stop naming the item that does this item's work instead (no earlier than any decision about the run), or nobody decided anything about the run and the harness had already settled its docket entry with the item or the publication. (2) The item closed at or after the recovery was decided, whatever closed it; the finding says when it closed and the close reason, and an item whose close time the tracker does not give is taken as closed since. (3) Another item holds the run's work as its replacement, while the run's item is still open: either the development manager's stop decision names the item doing the work instead, or an unfinished item broken out of the run's item after the recovery was decided names the run in its title or description and says it replaces, rebuilds or supersedes its change. A child item that only builds on the change or cites the run sets nothing aside. (4) The run is a document's publication, which stands as its own item and has no tracker item to read: it published its document; or the recovery is a re-run or a repair and the run has ended, whenever it was decided, because both actions read the run's item from the tracker before they start and the tracker holds none, so neither can ever start; or the development manager retried or retired the document at or after any other recovery was decided. This is read from the run's own record, the tracker is never asked, and the finding is kept on the triage record with no item note. Asked when the carry-out chooses a recovery and again before it carries one out, so nothing is attempted, spent, or claimed. Recorded on the item's triage record with a note on the item naming the run and the merge, settlement, close or replacement, and what the run's own record says of its branch and worktree; a request to finish a merge is also written onto the run's own request as not carried out, so it is not asked again. Nothing is removed, and the docket and the holds read it as settled rather than as a decision to make. An item closed before the recovery was decided, with none of the records in (1), keeps the recovery for the action's own checks to refuse: a recovery decided after a close is somebody deciding past it. A continuation the harness fires itself is refused the same way as in (1) and noted on the item once. A run whose own change merged and whose publication finished is never announced as stopped, whatever blocker reaches its record later. | Nothing needs to. For (1) and (2), reopening the item and recording a new decision about the run makes a recovery of it apply again; a reopened item is never read this way. For (3), the replacement carries the work, and the development manager recording a new decision about the run after the replacement was made makes a recovery of it apply again. For (4), a re-run or repair of a document's publication run never applies; the development manager acts on a stopped publication through the document decision instead, retrying the document to publish it again or retiring it to end its publication. |
| `merge-dropped` | A repair was decided on a run whose approved change the forge did not merge — dropped from its queue, or withdrawn after waiting past `triage.stuck_merge_age` — nothing was ever returned to its developer, and the change cannot be brought up to date from the run: it was promoted locally, its pull request is closed, or its branch, worktree, approval, developer session or remaining resumptions are gone. Where none of those holds, the repair is carried out instead by putting the run back at its merge, bringing the kept change up to date with the target, checking and reviewing it again, and queuing the merge again, with no repair attempt counted unless that conflicts. Recorded on the item once, with the forge's reason the run carries and why the change cannot be replayed. | A re-run, which builds the change again on the current target branch, or a re-arm of the same merge where the forge's reason has passed. |
| `backend-unavailable` | The stopped run's developer worked on a backend this harness can no longer start — the project no longer describes it, or this build cannot launch it — so its session cannot be carried on, reported as `RecordedBackendError`; or it worked on a backend other than the configured developer's and neither its record nor the run's own lines in the spend log name the model it was developed with there, reported as `RecordedModelError`. A run's developer is always invoked on the backend the run recorded, never on the one the developer is configured for now, and on that backend with the model the run was developed with, never the configured developer's. | A re-run, which starts the item again on the configured backend; the run's session stays on its record. |
| `check-reruns-spent` | A decided repair would run checks a time limit left unfinished again on a candidate whose reruns or time allowance are already spent. The bounds are shared by the harness's own continuations after either limit and by decided repairs, and are never reset by a restart or a change of path. | A re-run of the item, which starts a new candidate from the change on the run's branch, merged onto the target branch with any conflicts left for its developer to resolve, or parking it. The run's branch, worktree, and session stay as they were. |
| `item-closed` | A re-run or a repair was decided on an item that is closed, whether finished or retired, and no record settles the run's work as `no-longer-applies` reads it: the decision was made after the item closed. It is refused once, whatever else about the run would have refused it too. A parking left on the closed item does not hold it back for an unparking first: closing an item leaves its parking in place, and a re-run of a closed item is refused for good rather than left waiting. | Reopening the item, where its work is still wanted, and a new decision; or another decision about the run, such as a wait or an escalation. A reopened item on its own does not have the refused decision tried again. |
| `run-gone` | The run the decision names no longer has a record. A record that is there and cannot be read is not this, and keeps the ordinary paced retry. | The decision recorded against a run of the item the harness still holds a record of, or an escalation. |
| `merge-landed` | A re-run was decided on a run recorded as merged, or one that failed while merging, and the harness read the remote target branch and found the run's commit there: its promoted commit, its pull request's head, or the merge commit the forge named. The change has landed, so a fresh run would do the work again. Where the commit is not there, a run recorded as merged has the disagreement written on its record, as the sweep for runs recorded as merged writes it, and the re-run goes ahead; a run that failed while merging simply goes ahead. A target branch that cannot be read, or a harness with no way to read it, starts nothing and spends nothing, and the re-run is tried again at the paced interval. | The development manager escalating the item to the Lead Product Manager, naming the commit the target branch carries, so the item is closed on that landing. Finishing the merge of a run whose change is already promoted is not built yet (the piece that builds it, yoyodyne-ifd.428.99.8): the recovery tool refuses such a run today, so it is not the way on. Asking the forge to merge again is never the answer either: it already has. The refused re-run goes on holding the item even where the stopped run left no branch or worktree, so no pull starts the finished work again. |
| `claim-lost-repeatedly` | The fresh runs one re-run decision started ended before they took the item, failed, cancelled or out of time, three times (`orchestrator.MaxLostRerunClaims`). Each such claim was given back, because a run that never held the item bought nothing and a re-run that never ran is never counted as carried out; the third is given back too, and the harness then stops carrying the decision out, so a tracker that keeps refusing the claim does not start a short run at every pull. Runs started before the decision are not counted. | Finding out why the fresh runs could not take the item, usually the tracker refusing the write that marks it taken, and the development manager then recording a new decision, whose count starts again. Until then the refused decision goes on holding the item, whatever the stopped run left, so ordinary pulls do not start short runs over the same refused claim. |

A refusal that can change — no free developer slot, the tracker not answering in
time, the item waiting on other work, the operator's pause — has no cause here
and is tried again. A tracker that does not answer in time is waited on, without
the pacing a refusal gets, for two tries in a row; on the third try in a row it
is recorded as refused, handed back to the development manager, and tried again
only at the paced interval (`orchestrator.MaxSlowTrackerTries`). A run whose
worker is live, or might be, is waited on the same way: nothing is started beside
it for two tries in a row, and on the third try in a row the decision is recorded
as refused on its entry, handed back to the development manager, and tried again
only at the paced interval (`orchestrator.MaxWorkerPresentTries`). Neither kind keeps a developer slot: a try that comes back
without starting a run gives its slot back, and the same pull offers it to the
next decision and then to the queue. A try that has not said whether its run
began within two minutes gives its slot back too, and is not counted against a
slot until a run of it is on record; if it then finds no slot free it is refused
for that and tried again.

Classification reads typed refusals and confirmed repository findings, never a
match on the refusal's prose. An unreadable branch or checkout is not proof that
it has gone, and a failed reading keeps the ordinary paced retry. A newly recorded
decision, even of the same kind about the same run, releases the permanent refusal
for another attempt; changing the item's notes or waiting longer does not.

A re-run asks nothing of the stopped run except that it has ended. A run that
ended with no durable blocker and no branch or worktree left is started again
from the target branch like any other re-run, and until the next pull with a
free developer slot does that, the item's hold says it waits on the harness. If
such a re-run is refused by one of the causes above other than `item-closed`, `merge-landed` and `claim-lost-repeatedly`, the decision stops holding
the item: nothing remains for a fresh run to start beside, so the next pull may
take it like any other ready item. The note written onto the item carries the
refusal and says the hold was released. A re-run refused because its item is
closed says nothing of the kind, since no pull starts a closed item: the note
says the item has to be reopened first, or another decision recorded. If the
item is reopened, the refused re-run does not hold it where the run left no
branch or worktree, and the item is started like any other ready item.

A refusal before the action starts spends no repair round, repair grant, or
re-run claim. The stopped run and whatever remains of its change stay as found.
Where the forge is asked after a re-arm has already been recorded as spent, that
spend stands; the carry-out record does not undo the action's accounting.

Other refusals keep their existing behavior: a directive, unfinished dependency,
or checkout somebody is using is retried after fifteen minutes; a spending
pause, intake hold, or full harness is attempted once while shut and again on
the first eligible pull after it opens. [Carrying out a decision](../work/decisions-and-watching.md#carrying-out-her-decisions)
describes the pass that applies those rules.
