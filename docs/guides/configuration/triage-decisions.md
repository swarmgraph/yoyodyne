---
id: triage-decisions
kind: guide
title: 'Carrying out a triage decision: re-runs, repairs, and re-armed merges'
covers:
    - internal/triage
    - internal/runrecover
checked_at: 943128e4fbea3565b21e3edfe95fde5d3f9ce11f
built: built
parent: recovery
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-30T05:21:11.396077Z
    reason: The refusal paragraph said a repair is always refused unless the stopped run is terminal. A run recorded running because a repair's dispatch was never confirmed is taken up again instead (internal/runrecover/carry.go interruptedRepair; internal/orchestrator/repaircontinue.go recoverContinuation). One phrase reworded to name the operator's pause, as the word check asks.
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-30T05:21:11.396077Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 153, for document-153.1 under the automatic approval policy
---
# Carrying out a triage decision: re-runs, repairs, and re-armed merges

Part of: overview > configuration > recovery

This guide is for an operator who wants to know what happens after the
development manager records a triage decision about stopped work. It answers
what `yoyo triage rerun`, `yoyo triage repair` and `yoyo triage rearm` each do,
what refuses each one before anything is spent, and what each records. [Triage
thresholds](triage-thresholds.md) says when work is put to the development
manager and what each decision spends.

## Recording a decision and carrying it out

Recording a decision and carrying it out are two steps. The development manager
can record twelve decisions, named as the harness stores them: `repair`,
`rerun`, `rescope`, `rearm`, `wait`, `escalate`, `stop`, `proceed`,
`retire-raise`, `retire-kept-change`, `start` and `cause-cleared`
(`TriageDecisionVocabulary` in `internal/runstate/triagedecision.go`). Three of
them have a `yoyo triage` command for the second step. Two of them are the opposite answers to
a run that stopped: `yoyo triage rerun` starts the item over in a fresh run,
from the change the stopped run kept where its branch is still there, and `yoyo triage
repair` continues the run that stopped on the change it already has. The third,
`yoyo triage rearm`, is about a publication rather than a run: it repeats the
merge request the forge dropped. A fourth action carries out no decision:
`yoyo triage resume` promotes an approved change the environment stopped short
of the target branch, spending nothing and asking nobody, because nothing about
such a stop is a verdict —
[the conversation guide](../conversation/the-triage-docket.md#resuming-an-approved-change-the-environment-stopped)
says what it records and what refuses it.

`yoyo triage rerun <run-id>` starts a fresh run of the item whose stopped run the
docket entry names. It takes the run and nothing else: the decision it carries
out and the reasoning it records come from the item's durable triage record
rather than from a flag. It is refused unless that run is terminally recorded and
still standing on whichever of the two docketed it — its blocker, or, for a run
that died before anything recorded one, the change it left behind — read from the
run's own record rather than from the
docket entry — and one docketed stoppage is re-run once, whatever the item's
budget still says. It is also refused unless a re-run decision about this
stoppage stands on that record, and names what is missing when none does. The
decision spends the item's re-run budget in the same write and authorizes exactly
one re-run, so what has already been claimed is read back against what was
decided. A stoppage nothing was decided about is refused, and so is one decided
otherwise; an item whose decisions have all been carried out is refused too. A
second stoppage needs a second decision — the counter is a total across the
item's stoppages, so neither it nor a decision about the first stoppage says
anything about this one — which past the once-per-item cap is an escalation
rather than a larger budget. The one thing that lowers the counter is a re-run
replaced before the harness started it: a later decision about the same stopped
run gives that re-run back to the item, and a re-run decided again about the same
run stands on what the first one spent rather than spending a second. Either
way the new decision names the re-run it replaced, and with team mode on the
return is recorded for the whole team. Whether the harness started it is read
from the item's re-run claims: a claim taken since the decision and not given
back means it started, and its re-run stays spent. The same replacement clears
what the harness last found trying to carry the replaced decision out, such as a
refusal for full developer slots, so status, the health check and the docket no
longer show the item waiting on it. It is refused, finally, unless the work item itself is one
a run may start on — open or blocked, with nothing it depends on outstanding.
Blocked is deliberately among them: stopping the run blocked the item, and a
status written when work stops and never rewritten when what stopped it clears is
not something to refuse a decision over, so re-entry supersedes the standing
blocker rather than waiting for somebody to remember to reopen the item. What
still refuses is unfinished work the item waits for, and an item that has left
the backlog. The intake hold applies too, because the harness is the one
choosing the work; a re-run under a hold starts nothing and claims nothing, so the
stoppage keeps its re-run for after the hold is lifted. A
[step only a person can take](../work/choosing-the-work.md#a-step-only-a-person-can-take) that
the item declares and nobody has recorded applies for the same reason and in the
same way: the re-run is refused before the claim, in the words the queue holds
the item with, and the stoppage keeps its re-run for after the act is recorded —
the development manager deciding a re-run is not the operator taking the step the
item reserved for them. The fresh run records
the development manager as having chosen it, cites the decision it read that from
— whose, which conversation, which turn — and carries the reasoning recorded with
it, which is what `selected-work-passes-intake-and-records-why` asks of anything
the harness chooses, made checkable.

**Every one of those refusals is made before the stoppage's re-run is claimed**,
and the claim is what spends it. A condition asked after the claim would spend
the budget on refusing to use it: the item's status is the one that showed this,
where a re-run of a blocked item was refused for the status and the next attempt
was then refused by the once-only guard, for a run that had never happened. So a
refused re-run leaves the stoppage its re-run and says so, along with what would
make it stop refusing, and asking again once that is true carries out the same
decision. The opposite order holds past the claim, deliberately: the claim is
taken before the run is started, so a process that dies between the two has spent
a re-run nobody took rather than taken one nobody recorded.

**A refusal the fresh run meets past the claim gives the claim back**, because
the pipeline asks the item's state, the repository's and the provider's again
where it would start, and any of them can have changed since this action asked
its own. A refusal made there reserved no run, so it claimed no work item, cut no
worktree and invoked no agent, and what says which side of the reservation it
stopped on is whether the outcome names a run at all. So the claim goes back, the
refusal says so, and asking again once it no longer refuses carries out the same
decision. A refusal that does name a run is a run that existed and did something:
its claim stands and is settled like any other.

**A parked item holds a re-run until it is unparked.** A parking is somebody
deciding the item is not to be started yet, and a re-run is the harness choosing
work, so a re-run decided about a stoppage of a parked item waits as the
scheduler's pull does: nothing is claimed, the decision stands, and the first
pass after the item is unparked carries it out with nobody deciding it again.
The development manager is told so when she records the re-run, with who parked
the item; the pass records the wait on the item's triage record at once, and the
docket, `yoyo status`, and the item's hold read it as waiting on whoever parked
the item rather than as something the harness owes. The one parking that does
not hold a re-run is the one the stopped run placed on its own item, such as an
evidence landing's, because the re-run is the decision that parking waited for;
a raise's own parking still waits for its owner to release it.

**A full harness is a state rather than a refusal.** `execution.max_concurrent_developers`
is read before the claim, from the same runs in flight the reservation counts, and
every slot being taken neither refuses the carry-out nor fails it: nothing is
claimed, the decision stands until it is carried out or the development manager
withdraws it, and asking again once a slot frees carries out the same one. The
item is meanwhile the open work the scheduler pulls from, which is the other way
it reaches a developer, and the two agree because this claimed nothing. The last
slot can also go between that reading and the reservation; a claim taken for a
run the reservation then refused for capacity is **given back**, because that run
provably never started — a reservation refused for capacity creates no run
record, claims no work item and runs no agent. A claim carrying a run is refused
rather than removed. A withdrawal the harness could not write is reported rather
than swallowed: the stoppage has then spent its re-run on a run that never
started. The claim stays recorded as spent, and the development manager's list
names it — on the entry of the fresh run where one was recorded, and otherwise
on the stopped run's own entry, which comes back onto her list until she decides
about the claim. Whether it goes back is her decision, which the harness carries
out — [a re-run claim spent on a run that bought
nothing](../clearing-up-after-interrupted-runs.md) says how. Nobody edits the
record by hand.

**A pause the fresh run meets gives the claim back too**, and for the same
reason. The operator's pause (`yoyo pause`) on all activity, an unresolved directive, work the
item waits on, and a held intake are all read where the run would start, which is
past the claim, and each of them stops the pipeline before it reserves a run,
claims the item, or invokes an agent. So a paused outcome carrying no run is that
same nothing: the claim is given back, the pause is reported in place of the run,
and lifting it and asking again carries out the same decision — rather than
meeting the once-only guard for a run nobody ever made. Two of the four are read
before the claim as well, which is not the same question twice: that reading
keeps a harness already held from spending anything, and this covers one that
arrives while the claim is being taken.

**A fresh run the environment refused before any agent of it ran gives the claim
back as well**, and it is one of two give-backs on the far side of the
reservation. A
worktree whose checkout the harness's own budget ended is the case it was built
for: the run was reserved and its record says what stopped it, but no developer
was invoked and no change was delivered, so the claim bought nothing. Both halves
come off the run's own record rather than from anybody's word for it — the
refusing site writes that nothing of the round ran, because it is the only thing
that can know, and the run's settle marks the round refused only once it has
proved the round delivered nothing. Every other claim carrying a run stands and
is settled like any other, whatever became of that run, including one whose round
the settle could not classify: a claim given back twice is one decision starting
two runs.

**A fresh run that ended before it took the work item gives the claim back
too**, and it is the other. Its claim was refused by the tracker or never
confirmed, so it cut no worktree and invoked no agent: it never held the item,
and the claim bought nothing. The run's own record is what says so — it records
no claim time, no worktree, and the failure that ended it — and the item is
given a note saying the stoppage's re-run was given back and the decision still
stands. A run that took the item and then failed keeps the claim.

The re-run is recorded beside the counters, one file per docketed stoppage at
`<state root>/projects/<product id>/state/reruns/`, and it carries what the stopped
run preserved. Its branch and worktree are **kept** while the fresh run has not
integrated — that is what a development manager's guidance points at when it says
what to cherry-pick — and **retired** explicitly once it has. Anything that could
not be retired stays kept with the reason recorded: a worktree holding
uncommitted work and a branch whose work nothing promoted are both left exactly
where they are, because nothing else records what they hold. Nothing automated
deletes the record, for the reason nothing deletes a counter file — save the
withdrawals above, which remove a claim that provably bought nothing: one whose
fresh run the pipeline answered before it reserved anything, one whose fresh
run the environment refused before any agent of it ran, and one whose fresh run
ended before it took the work item. A claim the development
manager decided to give back is not removed: the record says it was given back,
on whose decision, why, and who carried it out, and it no longer counts as
spent, so the stoppage may be claimed again — the new claim keeping every
earlier give-back.

A retirement is written onto the stopped run itself as well, under that run's own
lease, because its record is what `yoyo status` and the docket read to say
whether its branch and worktree are still there. A stopped run promoted nothing,
so the removal names the run that superseded it — `artifacts_retired_by` on the
run's state — which is the second way a recorded removal is earned beside a
promotion of the run's own. The third is `worktree_swept_at`, written by the
[convergence sweep](../clearing-up-after-interrupted-runs.md) when it retires
an old stoppage's checkout to keep a machine's worktree registrations bounded;
it earns the checkout alone. Where that checkout held uncommitted work,
`preserved_work_ref` names the ref it was recorded on first — the run's record is
the only place that connects the ref to the item it belonged to, and the sweep
writes the ref onto the work item too, so the person picking that item up has a
route to the work rather than only the failed run's own note naming a directory
that is gone. The fourth is `branch_swept_at`, written by the same sweep when it
deletes a branch whose work the target provably carries; it earns the branch
alone, and it is recorded because `Preserved()` asks `branch_removed` and nothing
else — a deletion nothing wrote down leaves the run advertising a branch that is
not there. If the
harness cannot write a retirement onto that run, the re-run reports it: the
branch and worktree are gone, and the run's record still says they are there.
You do not have to fix the record yourself. Every `yoyo reconcile` pass reads
the re-run's own record, looks in the repository, and writes onto the stopped
run whatever really is gone, naming the fresh run as the re-run would have. A
write that still fails is printed as retired but not recorded, and is counted
with the pass's other cleanups that keep failing. After three passes failing the
same way it goes to the development manager, who decides it with
`retry-cleanup` or `stop-cleanup`
([deciding stopped work](../conversation/deciding-stopped-work.md)).

The pull request the stopped run published is the third artifact, and it is
retired at the same moment: once the fresh run has integrated, that request
carries work that landed by another vehicle and will never merge, so it is closed
with a comment naming that vehicle and the remote branch it published is
deleted. The run's own record keeps which vehicle retired it — `superseded` on
its `pull_request` — which is what stops the
[convergence sweep](../clearing-up-after-interrupted-runs.md) asking the forge
about a request that is already closed. That sweep closes the same requests for
every stopped run nothing triaged, so a project wired without forge access here
loses timeliness rather than the cleanup. The fresh run integrating nothing
retires nothing: the request stays open, as pending work on a preserved branch.
A promoted run's publication that nothing asked the forge to merge, handed back
by the re-run, is retired the same way once the fresh run lands — its record then
carries both `handed_back` and `superseded`.

`yoyo triage repair <run-id>` is the other half of the same pair, and it starts
nothing over. It re-enters the stopped run's
own repair loop: the same branch, the same worktree, the same developer session,
and the reviewer's findings handed back exactly as they were written, beside
the decision and the item as it now stands
([what a repair is given](../work/running-an-item.md#what-a-repair-is-given)). A run
whose record holds no developer session — its session's budget ran out before
the provider reported one, the provider never returned one, or the harness
carried the run on itself at a step with no developer — is not refused for it:
the repair starts a fresh developer session in the same worktree on the same
change, hands it the failure, the run's record, and the work item, and spends
the grant exactly as re-entering a session would. The run's record says the
repair started a fresh session and why. A stall or a check-stage continuation
still needs the session it stopped in. A developer attempt whose provider
reports no session keeps the session the run already held on its record, so a
run the harness continues past a silent session does not lose it.

An outstanding recovery decision or automatic continuation at checks or after a
silent provider stall keeps that checkout and branch out of the maintenance
sweep. Intake or capacity delays leave them intact, as does a check refusing a
recorded recovery decision. An interrupted developer's uncommitted work stays in
its checkout for the continuation. If the checkout is already missing, a recorded
repair or automatic check continuation may restore it at its recorded path from
the surviving branch. The branch must
still point to the exact completed commit the harness recorded and pass its
ownership checks. Restoration keeps the run identifier, developer session, and
consumed budgets. Check approval
is cleared durably before restoration writes the checkout; a run stopped at review
returns through checks before review can proceed.
An unfinished restoration is also recorded before writing. After a restart,
the harness requires a complete, clean checkout at the recorded revision before
it clears that record and continues the same decision or check stage. Removal
flags do not cancel an automatic check continuation: its action checks the
repository and restores a recoverable checkout before spending a continuation. A refused
restoration spends none and returns the stoppage to the development manager.

Restoration never overwrites an existing path or forces a branch out of another
checkout. A missing or changed branch, unverifiable ownership, an unfinished
developer attempt, or work captured separately on a preserved-work ref refuses
branch-only restoration. Missing uncommitted work is never reported recovered.
The decision remains standing, no continuation is spent, and the development
manager decides what follows.

Restoration writes through opened directory handles, so replacing the checkout
root with a symlink cannot redirect the files outside it. Git supplies the
committed objects without creating the checkout. Existing index and export files
are replaced with new files, preserving the contents of files hard-linked
elsewhere. Checkout filters selected by the recorded tree's attributes refuse
restoration because committed objects cannot prove those filters' output was
recovered; unused filter definitions do not refuse restoration. Such a refusal leaves
the branch and recovery decision available for the development manager.

**What it may hand the run is the grant the development manager already
recorded**, and it spends nothing of its own. Deciding `repair` is what takes the
item's grant — the attempts the decision states, or `repair_grant_attempts`
where it states none, refused there where that is more than the item has left —
so this reads that record for how many attempts it is worth
and hands the run exactly that. Like a re-run, it takes the run and nothing else:
the decision it carries out and the reasoning the run and the item record come
from the durable triage record of the item that run was made for, and the
account it writes cites the conversation and the turn the decision was recorded
on. A stoppage with no repair decision standing about it on that record is
refused naming the record that is missing — which is also what a repair
recorded about some other run meets, so a decision is only ever carried out
against the run it names — and a run whose own record names a different item
from its docket entry is refused naming both. An item whose grant the harness
has already carried out is refused too, which it counts from the continuations
the item's runs record. Past the once-per-item cap a second is an escalation rather than a larger
budget, and an item with no rounds left never gets a grant to carry out at all.

Five more things refuse it. The stopped run has to be really over, terminal and
still standing on whichever of the two docketed it, read from the run's own
record rather than from the docket
entry. The one exception is a run recorded as still running because a repair was
written to it and its dispatch was never confirmed (`dispatch_pending`). Where
that continuation carries the repair decision standing about the run, was not
one the harness made on its own, has not had its round given back, and no
process holds the run, `yoyo triage repair` and the harness's own carry-out take
the same continuation up again rather than refusing, spending no further attempt
or grant (`interruptedRepair` in `internal/runrecover/carry.go`,
`recoverContinuation` in `internal/orchestrator/repaircontinue.go`). A run
recorded running with no such continuation is still refused, and what taking one
up again records is described below. The run has to have recorded a repair input — a replay conflict is one,
recorded on the run before it stops, so the continuation hands the
run's current developer session the conflict to reconcile on top of the target; a run whose provider kept refusing, or that died before
anything judged its work, never had a failure returned to its developer, so
there is no repair loop to re-enter, and a re-run is what those need. The one exception is a stall — a provider
the harness stopped on time, settled by the sweep with the developer session
preserved — which is continued at the step it stalled in: the developer attempt
in that session, or, for a run stopped at its checks or its review, that step
asked again on the change it has with no developer invoked. The preserved worktree has
to be as the harness left it: what a continued developer is handed back is
whatever is in that worktree, so a HEAD that moved — an operator mid-surgery, an
agent that committed — is a person's to decide about, and the refusal leaves the
item blocked and says so. And that worktree has to still hold the change: a
checkout the harness would call its own and that holds nothing passes the check
above and fails this one, and a developer handed the reviewer's findings and an
empty directory delivers an empty repair or reinvents the change from them, with
nothing in the run's record afterwards to tell either from a repair that went
well. A stall is not held to that last one, for the reason the resumed run below
exempts the same case: nothing was handed back to be about a change, and an
empty worktree is what the attempt it is owed starts from.
And the decision standing about the stoppage has to still be the repair:
one decision stands per stopped run, and a re-run, an escalation, or a wait
recorded in the repair's place released the rounds the repair had reserved (see
[what spends a round and what does not](triage-thresholds.md#what-spends-a-round-and-what-does-not)),
so a repair carried out on that run afterwards would spend attempts the item's
record no longer holds room for, on a decision nobody holds any more. The intake
hold applies for the reason it applies to a re-run: this spends on a provider,
and the development manager naming the item is not the operator naming it.

**The resumed run asks the same question again**, and blocks rather than
spending where the answer has changed. That is the enforcement rather than a
second opinion: it binds every route into a run that continues a change — this
action, an interrupted process a later invocation picks up, and whatever
re-entry is built next — because a worktree that lost its change looks exactly
like a valid one and is caught by nothing else. It is asked of every resume whose
worktree is supposed to hold a change already, which is two different cases: a
run picked up inside its repair loop, which carries a failure returned about a
change it made, and a run picked up at the checks or at the review, which has
completed a developer attempt and has nothing else for those steps to judge. Only
the run owed its first attempt is exempt, because an empty worktree is what that
attempt starts from. The blocker it records names the run's branch as where the
preserved work is, and says plainly that nothing was developed, checked, or
reviewed, because the empty diff behind it is not a verdict on the change.

**A fresh run is refused where a repair is owed**, which is the same loss
arriving by the opposite route: nothing is handed back at all, and a run starts
clean on an item whose last run stopped with its change preserved. The fresh
worktree is a perfectly valid one off the target branch, so nothing downstream
notices; what makes it visible is the stopped run's own record — terminal, its
blocker standing, a failure returned to its developer, and a branch that still
carries the change. So `yoyo run` reads that record before it reserves anything,
and refuses, naming both the repair that would continue the change and the re-run
that would deliberately start a fresh run, carrying the kept change forward with
any conflicts left for its developer to resolve, or starting from the target
branch where that change's branch is gone. The one fresh run of such an item that is
right is the re-run, and it says so in the record before it starts: triage claims
it against the stoppage, and a claim naming that run is what lets the fresh run
through. Nothing is reserved, claimed, or created by the refusal, so carrying out
either decision afterwards costs the stoppage nothing.

**And the repair itself is dispatched to the run it is about**, which is the
other end of the same loss. Every recorded instance of a repair round going
missing was a dispatch that started something fresh instead — the scheduler
pulling the item off the backlog, or somebody naming it with `yoyo run` — so a
carry-out that only named the item was one a fresh run satisfied. It names the
run as well, and the entry point it names it to re-enters that run or refuses:
it reserves nothing, claims nothing, and creates no worktree, whatever it finds.
A dispatch that finds no run in flight, or a different run of the same item,
says which of the two it found and stops there, leaving the stoppage and its
branch as they were. The refusal in `yoyo run` above is then the backstop for
the routes that never carried repair intent at all, rather than the only thing
standing between a repair and a clean worktree.

**A repair supersedes the blocker rather than needing somebody to remember to.**
The run that stopped blocked its item and recorded the blocker on its own state,
which `yoyo status`, `yoyo reconcile`, and the docket all read as the fact that
it has stopped. So re-entry clears both at the moment it happens: the item is put
back with the decision recorded on it first, and the run's blocker is cleared onto
the continuation that supersedes it, which keeps the words it was recorded in and
the grant that bought the attempt. The order is the item first, because a run
recorded as running behind an item that still says it is blocked is the one
half-finished state nothing else here would notice. The note before the claim
describes preparation, and the success note is appended only after the run's
continuation has been saved and read back. A refused claim or an unconfirmed save
reports that outcome and dispatches no developer. A save that replaced the record
but failed to confirm its durability is reported as uncertain, even when the
continuation can be read back.

Preconditions are checked before the item claim, but later failures can leave
the item claimed or the continuation and its expenditure already recorded.

Recovery reads the item and run before making another transition. It reuses an
item already claimed and confirms a continuation already recorded for the
standing repair decision without adding another continuation, attempt, or grant.
The recorded continuation carries `dispatch_pending` until the pipeline confirms
that it adopted and accepted the named run. A pause before adoption can name the
existing run without accepting it, so its dispatch remains pending. Later
scheduling passes offer a pending continuation whose run has no live lease
holder, even though it has consumed its grant and still occupies a developer
slot. Recovery confirms durability and reuses that slot before dispatching; it
takes no new slot or grant. A live leased run is left to finish, and an accepted
dispatch is not offered again. A repeated repair command reads and reports an
already served continuation without another continuation or dispatch. Success
notes carry a separate `success_note_pending` marker on their continuation.
Accepted dispatch and a completed run leave an unconfirmed note pending: later
pulls retry note delivery without taking a developer slot, making a new
continuation, or charging another attempt. Recovery checks the item's existing
notes before appending a missing success note or recognizing one whose response
was lost, then records its confirmation. If execution has completed but its
dispatch acknowledgement was not saved, the terminal record and completion time
confirm that the latest continuation has ended; note recovery records both
acknowledgements without dispatching again. It leaves live leased runs alone.
Once the continuation is confirmed, a failed note is reported alongside it
rather than making a recorded continuation look absent.

The continuations are recorded on the run itself, under `repair_continuations` in
its state file, and they are what the continued run's repair loop adds to
`execution.repair_attempts_before_replan` to know what it may spend. They are
also how the harness knows what a grant has already bought: summed across an
item's runs, they are what a second re-entry is refused against.

`yoyo triage rearm <run-id> --reason "<the recorded decision>"` is the third
carry-out, and it is about the other thing that stops: an approved change
published to a forge that queued its merge and then dropped it. **It repeats
exactly the request the reviewer's verdict authorized** — the same pull request,
by the method that verdict's own merge recorded rather than one this action picks,
pinned to the commit that was integrated — and it overrides nothing to do it.
Administrator privileges are never used, and repeating an identical request is
not merging past a requirement: the forge's requirement machinery runs again in
full, which is the whole reason the design permits it.

**It is bounded per publication rather than per item**, at one. The development
manager's decision spends that publication's budget as it is recorded, and what
says the decision has been acted on is the publication's own durable counter, on
the run's record, written before the request is made. A publication with as many
re-arms made as decided has had everything triage decided about it carried out,
so a second drop of it is refused here and recorded as an escalation on the item:
the blocker the sweep leaves for a second drop says so in as many words. The
decision itself is read back too, as the re-run's is: one decision stands per
stopped run, so a re-arm the development manager recorded and then decided to
escalate instead leaves the budget spent and the standing decision an escalation,
and a re-arm is refused on that record rather than carried out on a decision
nobody holds any more. The account it reports cites the conversation and the
turn the decision was recorded on; the `--reason` is the words given to this
command, attributed to that rather than to the role.

**What refuses it, all of it asked before anything is spent.** The forge's own
merge state has to name nothing only a person can satisfy — a conflict with the
base branch, a request still in draft, a base branch that has moved ahead, a
protection rule the request does not meet — and a state that could not be read
refuses too, because this is a check that must pass before the merge is asked for again. The request has to be unchanged: its head is
still the commit the run integrated, and the remote target still passes the same
pre-merge content check the original promotion ran. And the work has to be settled —
the run that made the publication terminally recorded, and no run of the item in
flight — which is the precondition a live incident bought, where a publication
re-armed under a live run left a hand-written amendment stranded on a preserved
branch. The intake hold does not apply, because a re-arm chooses no work: it
repeats a merge request an approving verdict already authorized, for a change
that already passed every check. On an unprotected target that change is already
integrated locally; on a protected one it is on its pull request and nowhere
else ([a protected target lands through its pull request](publishing.md#a-protected-target-lands-through-its-pull-request)), and the re-arm
is how it lands — either way, nothing new is selected.

It takes the target branch's promotion lease before it asks the forge for
anything, so it queues behind whatever is promoting into that branch now — a
re-arm is an integration retry against the target branch, and
`one-promotion-per-target-branch` binds it as it binds the promotion itself. The
lease covers the forge reads and the pre-merge check as well as the merge, and
not the merge alone: that check on the remote target is the evidence the repeated
request stands on, and a promotion admitted between the check and the merge
invalidates it. Everything answerable from the harness's own records — nothing
docketed, a live run, no decision left to carry out — refuses in front of the
lease, so an ordinary refusal holds up no promotion. A merge the forge queues
again puts the run back where `yoyo reconcile` settles it, and clears the run's
own record of the drop — the publication failure and the blocker that said the
forge had let the merge go — so `yoyo status` stops describing a publication that
needs a person while the forge is holding the merge again. The work item's
blocker is the sweep's to settle on what the forge does next: a merge closes the
item, and a second drop writes a fresh one there.

The other four decisions still carry themselves out no further than the record:
a re-scope, a wait, and an escalation ask for no action at all, and a crossing
moves a cap and asks for nothing either — what it makes recordable is the
decision it was for, and that decision is carried out as above. The budget is
spent when the decision is recorded, which is the same order every counter here
is written in — an attempt nobody took rather than one nobody counted — so a
decision nobody acts on has still cost the item its budget. The one exception is
a re-run that a later decision about the same stopped run replaces before the
harness started it: its re-run is given back, and the same re-run decided again
spends nothing more.
