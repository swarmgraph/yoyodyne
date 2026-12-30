---
id: stopped-runs-decisions
kind: design
title: 'Stopped-run decisions: bound to the stop they answer, written on the run record, with repairs counted in attempts'
supports:
    - v1-goals
covers:
    - internal/runstate/triagedecision.go
checked_at: 53445783cc87524180e24a9be953f0e418caafe8
built: partly built
parent: stopped-runs-design
status: active
revision: 8
changed:
    action: amended
    by: architect
    at: 2026-12-30T23:34:39.620745Z
    reason: 'The work on documents that no longer match what is built (yoyodyne-hczrn). The design was marked proposed though both slices it describes (yoyodyne-ifd.428.99.4 and yoyodyne-ifd.428.99.5) are on main. Read against the code at 53445783cc87: it is now marked partly built, and a new section says what is built and what is not. Four statements are corrected to what the code does, and why each is right is said beside it: how a decision on a publication is bound (section 2), where a decision is kept for a run whose record keeps no stop (section 3, point 6), the check at carrying out that the budget names a decision, which is dropped as not needed (section 4, point 2), and a refused decision, which puts the stop back on the list and so never settles it for good (section 6, point 2). The one part of the narrowing still to build gets a build piece.'
approved:
    policy: approvals.designs
    revision: 8
    by: harness
    at: 2026-12-30T23:34:39.620745Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 210, for document-210.1 under the automatic approval policy
---
# Stopped-run decisions

Part of: overview > stopped-runs > stopped-runs-design

This is step 3 of [the stopped runs design](stopped-runs-design.md), the development manager's decision on a stop, as slice 3 of the stopped-run recovery build (yoyodyne-ifd.428.99.4) builds it. It answers the question run 6796eae1 raised on December 21, 2026. That question was read against main 64414b3e, in `internal/runstate/triagedecision.go`, `triage.go`, `docket.go`, `runstop.go` and `runupdate.go`. Slice 2, [the development manager's list of stopped runs](stopped-runs-list.md), works the list out from run records. This slice puts the decisions on those same records.

It serves the autonomy goal: a stop she has decided stays decided, and is never put in front of her again as undecided.

## What is built and what is not

Read in the code at main 53445783cc87 on December 30, 2026. No test was run for this account.

Built:

- Sections 1 to 5: the closed list of decisions, what binds one, the one check and the one recording function, the harness's own closures on the same list, and repairs counted in attempts (`internal/runstate/stopdecision.go`, `stopdecisionrecord.go`, `stopdecisionspend.go`).
- Section 6 for the harness's own closures: the run index stops naming a run once every stop the list would show from its record is settled for good by one of them (`internal/runstate/settledforgood.go`).
- Section 7: the two old logs are read only for what a run record cannot say.

Not built:

- Giving the item back, and asking the Lead Product Manager, through `run.recover` (yoyodyne-85g0x). It is piece 1 of [the stopped runs design's build pieces](stopped-runs-design.md#build-pieces-not-yet-built).
- The rest of section 6, point 2: a stop whose decided repair or rerun has been carried out is not yet settled for good, so its run stays named by the index. It is the build piece at the end of this design.

## 1. Which decisions there are

The development manager's decisions stay the twelve words `TriageDecisionVocabulary` declares. This slice removes none and adds none. Step 3 of the stopped runs design lists them by what they do, and done condition 1 of this slice copied that list. The two lists match as follows.

- **Continue:** the `continue` action of `run.recover`, which only she holds. It has no triage word, and this slice adds none.
- **Repair** with a stated number of attempts: `repair`.
- **Rerun:** `rerun`.
- **Finish the merge:** the `finish-merge` action of `run.recover`, or `rearm` where the forge accepted the merge and then dropped it.
- **Wait,** with what ends it: `wait`.
- **An unresolved hold, with its owner and when it is looked at next:** a `wait` that keeps the stop listed, as step 3 says. It is not a decision of its own.
- **Ask the Lead Product Manager:** `escalate` naming her. `escalate` also names the architect, or the operator for a reason on his closed list, as today.
- **Give the item back:** not built, as said above.

`rescope`, `retire-raise`, `retire-kept-change` and `cause-cleared` also answer a stop, and stay as they are. Three words answer no stop and are left exactly as built. `stop` and `proceed` answer a run still in progress, and `start` answers an item that has never run. None of the three is bound to a stop or written on a run's stops by this slice.

The item's done condition 1 is reworded by the development manager to match this section. Rejected: removing the words step 3 does not list, because each answers something step 3 also has to answer, and taking one away would leave an entry with no decision that settles it; and adding `continue` and `finish-merge` as triage words, because `run.recover` already carries them, and section 3 makes both ways write one record.

## 2. What binds a decision

Every decision that answers a stop names that stop and how the run stood when she read it.

1. **The entry.** A decision names the stop's attempt and its stop time, exactly as the stop is recorded. Her conversation copies them from the entry she read; she never types them. A decision on a publication is bound in one of three ways:
   - on a run that has stopped, it names the run's latest stop, and it settles the publication's entry where it was made no earlier than that entry;
   - on a document run or a weekly header landing, it names the date the publication's entry is dated from, as section 6, point 6 says;
   - on a run whose record keeps no stop, such as one whose approved merge the forge has held too long, there is no stop to name, and section 3, point 6 says where it is kept.
2. **How the run stood.** The run's saved status and step, as the entry showed them. A run that stopped before it reached any step is named as standing before its first step.
3. **Refusals.** The decision is refused, saying the state moved and naming what differs, where the run has a later stop than the one named, or its saved status or step is not the one named. It is also refused where the named stop is not on the record.

`run.recover` already carries these and more: a health observation and its age, and whether a worker is live. This slice does not add those to the triage decision. Both ways are held to one check on a decision about a stop, and write one record.

## 3. Where a decision is written

1. **One function.** One function in `internal/runstate` records a decision that answers a stop of a run that has a run record. The triage decision and `run.recover` both reach it, for every action of either that answers a stop, finishing a merge and continuing included. It makes the checks of section 2 and the check of who decides in section 5. The budget check of section 4 is made before it, under the same lock.
2. **On the run record.** The decision is appended to a list of decisions on the run record, through a narrow update under the run's write lock (`Store.Update`). That is the store's existing way of changing one part of a record without overwriting a save by the run's own worker. Each recorded decision carries an identifier made when it is recorded, the stop it answers, the status and step it was bound to, the action, the reason, who decided, the conversation and turn, when, and the attempts granted for a repair. A recorded decision is never changed or removed. It does not say whether it came through the triage decision or through `run.recover`, so the two ways write the same record; a request through `run.recover` has an entry of its own on the run.
3. **The action.** The action is one of a closed list of fourteen, held in one place in `internal/runstate`: the twelve words of `TriageDecisionVocabulary`, and the two `run.recover` actions that answer a stop, `continue` and `finish-merge`. The two are recorded under those names and are not added to `TriageDecisionVocabulary`, so the triage decision still offers and accepts exactly the twelve words, and `run.recover` still offers its own actions. The recording function refuses any other action. The function that says which decisions an entry accepts (section 4) answers from the same list, so a finish is offered only where the recording function would accept it: an entry whose change is approved, or whose merge the forge accepted and then dropped.
4. **What a finish settles.** A `finish-merge` recorded for a stop is the development manager's decision, recorded as hers, and settles that stop: the stop leaves her list as soon as it is recorded, not when the merge is carried out. Carrying the merge out is the harness's, as today. Where carrying it out fails, that failure is a new stop on the run, with its own entry, and the decision recorded for the earlier stop never settles it. `continue` is recorded and settles its stop the same way.
5. **Which decision stands.** The latest decision recorded for an entry is the one shown and acted on. The replacement rules stay those of `RoleDecisionReplaces`, with one exception, for a wait:
   - The same decision recorded again says nothing new and changes nothing. So does a decision recorded again under its own identifier, as after a crash (section 4, point 2).
   - The exception: the development manager recording a wait again, over a wait of hers that still holds, is her deciding to keep holding the stop. It is recorded as a new decision. The entry's time on her list moves to it, and the wait's lapse is counted from it. It spends no attempts and no reruns.
   - A wait naming no work does not replace a repair, rerun, continue or finish still to be carried out.
   - A decision recorded for one stop never settles a later stop.

   The tests: the same wait recorded twice leaves two decisions on the record, the entry dated from the second, and its lapse counted from the second; the same repair recorded twice leaves one decision and takes nothing more from the budget.

   Rejected (December 23, 2026, from the developer's report on slice 4b, yoyodyne-ifd.428.99.5.4): treating a wait recorded again as nothing new, because the first wait would lapse and the stop would come back to her as undecided right after she had decided it again.
6. **The two old records.** From this slice on, a decision that answers a stop of a run with a run record is not written to `docket-closed.jsonl`, and not to the item's triage record's list of decisions about its runs. Decisions written there earlier are still read for runs whose record carries none, so nothing settled comes back. The kinds of entry [the list design](stopped-runs-list.md#retiring-the-two-logs) keeps in the logs keep their decisions there too. So does a decision on a run whose record keeps no stop, and the harness's closure of a publication: neither has a stop on the record to be written against. The decision on such a run is checked for who decides and for what the entry accepts, and the harness checks the run again when it carries the decision out. The closure `RecordDecidedStop` writes for a stop she asked for is on the stopped run's record. The run's continuation still carries what the harness needs to carry a finish or a continue out; it is no longer where the decision is recorded.
7. **The harness's own closures.** Where the harness settles or takes on a stop of a run with a run record (by confirming a merge, continuing a run, finding the item closed, or ending a wait because the work it waited on landed), it records that on the same list, as the harness, by a function of its own beside the first. A closure by the harness still stands against a later decision by a role, as `Close` makes it today. Confirming a merge she decided to finish is such a closure, recorded after her decision and not in place of it.
8. **The item's note.** The run record is the one record of a decision. A decision through `run.recover` need not write the item note the triage action writes, and a test comparing the two ways compares the run records only.

Rejected: putting the decision on the stop itself, because no part of a recorded stop changes after it is written; a store of decisions beside the run records, because a second account disagrees with the first, which is the failure step 3 ends; writing through the run's own whole save, because the worker of a run that is continued would overwrite it; and recording a stop on a run that never stopped so that a decision on its publication has something to name, because the record would then say something that did not happen.

Rejected for finishing a merge (December 22, 2026, from the review of run 7c6d7cb4 on yoyodyne-ifd.428.99.4.1.5): recording a finish only as the harness's closure once it is accepted or carried out, because section 5 says a closure by the harness is not a decision, so her decision would be recorded as nobody's, and the stop would still show as undecided between her asking and the harness confirming; leaving finishing a merge out of the one function, because then a stop she answered stays on her list, which is what this design exists to end; and adding `continue` and `finish-merge` to `TriageDecisionVocabulary`, as section 1 already rejects, because the triage decision would then offer two actions that only `run.recover` carries out.

## 4. One unit: the attempt

Rule 3 of the stopped runs design, and the counting that landed with yoyodyne-ifd.428.86.

1. **What an attempt is.** One developer session handed the run's kept change under a repair, whatever it is handed with: the reviewer's findings, a failing check, or, for a run that stopped before anything judged it, the stop's own reason and step.
2. **The grant.** A repair names its attempts. The item's budget of attempts left is checked first, under the item's triage lock. A grant larger than what is left is refused at once, naming what is left. Otherwise the attempts are taken from the budget and the decision is written, both under that lock, so no other grant comes between them. The budget's record names the decision's identifier, and taking from it again for the same identifier changes nothing. That way a crash between the two writes is mended by recording the decision again. Nothing asks again, when a repair is carried out, whether the budget names it: the decision is written only after its attempts were taken, so a decision without them cannot be on the record.
3. **Spending.** Each attempt spends one of the attempts granted, and never more than the grant. An attempt whose verdict charged nothing gives its attempt back, as the review-round accounting gives back a round today.
4. **Reruns** are counted apart, one for each stop, as step 3 says.
5. **What the record says.** The run's reason, the item's note and the list say the grant and what is left in attempts alone. They stop saying "one repair grant, which bought N attempts".

**A run that stopped before any check ran, with its change kept** (done condition 6, from report-5050b9baa8f6ab7297dafbee9cc835e8). A repair is accepted on it. Its first attempt hands the developer the kept change in the same branch and worktree, with the stop's reason and step, and the run goes on to its checks from there. Step 8 of the stopped runs design says a repair is never used where nothing in the change needs mending. That means a change already approved, which finishing the merge or continuing answers. It does not mean a change nothing has judged yet. Every decision the list offers for an entry is one the recording function accepts for it. Both answer from one function that says which decisions an entry accepts, so the offer and the refusal cannot disagree.

Rejected: counting grants and attempts apart, because two units on one budget are what yoyodyne-ifd.428.86 found widened past the decision; and only a rerun for such a run, because it throws away finished work that nothing judged wrong.

## 5. Who decides

Only the development manager records a decision that answers an entry. The recording function refuses any other one who decides: a program manager, the architect, the Lead Product Manager, and a person acting on a role's behalf. The harness records its own closures (section 3, point 7) and its acts while she is unavailable, as section 7 of the stopped runs design allows. Neither of those is a decision. The operator's `yoyo triage override` is his own act, recorded as his, and is unchanged.

## 6. The run index stops naming settled runs

This is point 6 of how the list finds a stopped run, and point 4 of finding publications, in [the list design](stopped-runs-list.md#how-the-list-finds-a-stopped-run).

1. **Narrowed.** The run index's field for marked stops is set only where the record keeps a stop, from its earliest marked one on, that is not settled for good. Its fields for an unfinished publication and for a document run handed over are decided each by its own entries, so a run can leave one field and stay in another: each clears once the record says the publication finished or the document run was decided. One function in `internal/runstate` decides each field. Because a later stop or a new decision can set a narrowed field again, the narrowed fields are treated like `InFlight`: wider before the record is written, exact after.
2. **What settles a stop for good.** A stop is settled for good only when nothing is left for anyone to do about it, the harness included. Leaving the development manager's undecided list (section 3, point 4) is a different thing: an entry she has decided is shown as decided, and its run stays named until what she decided has ended. The harness carries decisions out, and closes entries, by reading the docket's listing (`Docket.List`, in `internal/orchestrator/carryout.go`, `carryrearm.go` and the `docket*.go` steps), and that listing reads only the runs the index names and the runs its lines name. So exactly these settle a stop for good:
   - a closure by the harness that ends the entry: confirming a merge, a finish she decided included; finding the item closed; or settling a stop left by a stall the harness continued. The merge queue landing the change (`settleQueueLandedPublications`) ends the run's publication, whose field clears by itself. This half is built;
   - a repair or rerun she decided that the run's record says was carried out and checked, once the run has ended again, and for a rerun while the harness has not given it back. This half is not built, and is the build piece below.

   These do not: a decision still to be carried out; a decision the harness refused to carry out, because the refusal puts the stop back on her list as undecided, with the reason; a wait, because it lapses or ends when its work lands; an escalation, because it waits on the role it names; and a closure by which the harness takes the work on rather than ending it, such as continuing a run or ending a wait because the work it waited on landed, because the harness's later steps for that run still find it through the listing.

   **What the missing half costs.** The harness closes nothing over a repair or rerun that still stands, not even when the item closes. So every run she has had repaired or rerun stays named, and the listing reads its record each time, for as long as the record is kept. Nothing wrong is shown; the reading only grows.
3. **The test that decides it.** Every harness step that reads the docket's listing finds exactly the same work to do with the narrowing as without it. The orchestrator tests that broke when every harness closure was counted are part of that test, and every assertion they make about work passes unchanged: the entries listed, what is carried out, the item closed or blocked, the holds, the run record, and a second sweep finding nothing. None of those is rewritten to fit the narrowing.
4. **The count of decided entries is not work.** `DocketBuild.Closed` is how many decided entries the list leaves out, shown so a reader knows they were settled rather than missed. No harness step reads it to find work. After the narrowing it counts the decided entries of runs the index still names. A run settled for good leaves the list entirely and is not counted, because counting it would mean reading it, which is what the narrowing stops. Its comment in `internal/orchestrator/triage.go` says so. This is the one expectation the tests may change, and only in a test where a run is settled for good under point 2: there the expected `Closed` falls by the number of runs so settled, with a comment saying those runs were settled for good and left the index. Every other line of such a test stays as it is. The tests known to need it for the harness's closures were `TestARearmOnAProtectedTargetLandsThroughTheForgeAndReconcileClosesTheItem` and `TestReconcileFinishesADroppedMergeSomebodyMadeByHand`, settled by a confirmed merge, and `TestAnEntryIsClosedWithItsItem` in `internal/orchestrator/docketclosed_test.go`, settled by finding the item closed; in each, the expected `Closed` after the run is settled moved from 1 to 0. A test where a run is not settled for good keeps its count.
5. **Format.** The index format moves on by one each time what a field means is narrowed, and its comment says why. The rebuild works out every field from every record.
6. **A decided publication on a retired document run** is never listed again (report-3db76160ea0ed446ad8dbf84bbc1da73). Its decision names the publication's own date, so it is joined to the entry by that date and not by a key that a later reading dates differently.

Rejected (December 23, 2026, from the developer's finding on yoyodyne-ifd.428.99.4.3): counting every decision and every harness closure as settling for good, because a decision not yet carried out, and a run the harness has taken on, would leave the listing their carrying out reads; and keeping a second list for the harness's steps, because two lists of the same runs disagree, which is what this design exists to end.

Rejected (December 23, 2026, from the developer's report 245e0bcc on the same piece): keeping a run named after its merge is confirmed so the count stays, because confirming a merge is the commonest way a stop settles, and the narrowing would then drop almost nothing; and keeping the count from somewhere other than the listing, because that is either a second account of settled entries, which disagrees with the run records, or a read of every record, which undoes the narrowing.

Rejected (December 23, 2026, from the developer's proposal 84c45495 on the same piece): naming each test one at a time as it fails, because every run settled for good drops the count for the same reason, and a list that grows one failure at a time costs a round of review each time.

Rejected (December 30, 2026): settling a stop for good when the harness refuses to carry its decision out, which an earlier revision of this section said, because the stop would leave the index at the moment it has to come back to her.

## 7. The last small step

Ruled December 23, 2026, for part 5 of slice 3, yoyodyne-ifd.428.99.4.4, on the question run c52db5e6 raised, read at main 7945946d in `internal/runstate/docketstops.go` (`stopOfLine`, `runStopEntries`, `stopEntryOf`) and against section 3, point 6 above. In this product, six stops listed from their run records had their decision only in `docket-closed.jsonl`, and two stops carrying no mark were on the list only through their line in `docket.jsonl`. Stopping every read of the old logs would have brought the first six back to her as undecided and dropped the other two while nobody had decided them. Both break the autonomy goal, so the old logs are read only for what a run record cannot say, and for nothing else:

1. **A stop the record keeps is listed from the record.** Every kind of entry for a stop the record keeps is built from the record, as an unstarted run and an escalation already are, including a stopped run that has a line. Where the stop has a line, the line gives only what the record cannot: the time it was written, which old decisions are joined by, the item's counters as they were read then, and what the repository was found to hold. For an earlier stop of the run, whose record no longer says which kind of entry it was, the line also gives the kind, and who raised an escalation and what they said. Its account of the stop (failure, check, findings, summary, blocker) is not read. Where the record and the line disagree, the entry says what the record says. Where the record cannot give a valid entry, the stop is listed as `stopEntry` builds it from the record, never from the line.
2. **A line still finds a stop that carries no mark.** A stop written before marks existed is found only through its line, as point 4 of [how the list finds a stopped run](stopped-runs-list.md#how-the-list-finds-a-stopped-run) says, and the line keeps finding it. No mark is added afterwards, because no part of a recorded stop changes after it is written.
3. **An old decision is read only where the record has none.** A decision or closure in `docket-closed.jsonl` for a stop is read only where the run record carries no decision and no harness closure for that same stop, as section 3, point 6 says. Where the record carries one, the record's stands and the old line is not read for that stop, with one exception: a role's decision kept there and made after the harness's closure on the record is read over that closure while the run index still names the run.
4. **Lines the record cannot stand for are read as today.** These are a line about no stop the record keeps (`stopOfLine` gives -1: a stop from before stops were kept, a merge queue set-aside, a change landed with environments still to check), the four kinds that keep their lines under [retiring the two logs](stopped-runs-list.md#retiring-the-two-logs), and a run with no run record.
5. **Nothing is deleted, rewritten or copied.** Neither log is changed. Nothing is copied from them onto a run record. No new line about a stop of a run with a run record is written, so the set of old lines this section reads is fixed and only gets smaller as its entries are settled for good.

This narrows done condition 1 of yoyodyne-ifd.428.99.4.4: the lines are no longer read for what the record says, and they are read for the things above.

**A later decision in the old logs about a run settled for good is not read** (December 23, 2026, from the developer's report eb20d385 on yoyodyne-ifd.428.99.4.3). A role's decision kept in the old logs and made after the harness's closure on the run's record is read over that closure only while the run index still names the run. Once the run is settled for good under section 6, point 2, it leaves the index, and nothing reads such a decision again. That is accepted, not mended, for two reasons:

- Every way a run is settled for good is the end of work that has already ended: a merge confirmed, the change landed by the merge queue, the item found closed, a stop settled after a stall the harness continued, or, once it is built, a repair or rerun carried out and checked. A decision made after that has nothing left to act on. A repair or rerun carried out on it would be refused as no longer applying.
- Only decisions written to the old logs in the stretch between the build that moved the harness's closures onto run records and the build that moved the development manager's decisions there can be affected. No new decision can fall into the gap.

Reading those decisions back would mean reading every run's record, which the narrowing of section 6 exists to stop. It could also bring back a stop nobody can act on.

Tests this part names: a stop with a line whose failure, check or findings differ from the record is listed with the record's; that stop's decision in `docket-closed.jsonl` still settles it where the record carries none, and is not read where the record carries one; a stop with no mark and a line is still listed; each kind that keeps its line, a line about no stop the record keeps, and a run with no record are listed from the line as before; neither log's bytes change across a listing; and no test expects a later decision kept in the old logs to put a run settled for good back on the list.

Rejected: copying the old decisions onto the run records once and then stopping every read, because it is a second writer of decisions that no role made through the recording function, a copy left half done by a crash is a second account that disagrees with the first, and it cannot help the stops that carry no mark; stopping every read and accepting what comes back or drops off, because six decided stops would return to her as undecided and two undecided stops would leave her list unsettled; putting a run back in the index when the old logs hold a role decision later than its closure, because finding one means reading the logs for every run settled for good on every pass; and carrying such a decision out, because the work it answers has already ended.

## Tests this slice names

- Each refusal: a later stop than the one named; a status or step that differs; a stop not on the record; a grant larger than what is left, naming what is left; a decision recorded by a program manager, the architect, the Lead Product Manager, and a person on a role's behalf.
- A grant of N attempts takes N from the budget and lets exactly N attempts run.
- Recording the same decision again after a crash between the budget write and the record write takes nothing more from the budget.
- A repair decided on a run that stopped while developing with its change kept is accepted, hands that change back, and spends one attempt.
- For every kind of entry, the decisions the list offers are exactly the ones the recording function accepts.
- A decision recorded through `run.recover` and the same decision through the triage action write the same record.
- A stuck publication whose document run was retired and decided is never listed again: the cases of runs c2059fd7, 7fe97bab and 0a205689.
- A run whose only marked stop is settled for good leaves the index field and is not read by the listing, and one whose latest decision is a wait stays named.
- A decision written before this slice, in either log, still settles its entry.

## Build piece not yet built

1. **A repair or rerun carried out and checked settles its stop for good** (about 200 to 300 changed lines, code and tests together). The second half of section 6, point 2, in `internal/runstate/settledforgood.go`. It stands alone because nothing else unbuilt touches that code. The index format moves on by one, so the runs already decided leave the index at the first rebuild. Tests:
   - a run whose decided repair was carried out and which then ended leaves the field, and is not read by the listing;
   - a run whose decided repair or rerun is still to be carried out, was refused, or is still going stays named;
   - a rerun the harness gave back keeps the stopped run named;
   - a later stop names the run again;
   - the test of section 6, point 3 passes with no assertion about work changed.

## Must never

Change or remove a recorded decision; settle a later stop with a decision about an earlier one; take attempts from the budget twice for one decision; grant past what is left; let anyone but the development manager record a decision; write a decision about a stop of a run with a run record to either log from this slice on; offer a decision on the list that recording it would refuse.
