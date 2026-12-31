---
id: guarantees-checked-where-the-act-happens
kind: decision
title: 'The December 15 failures: each guarantee is checked by its owner at the moment it acts'
built: partly built
parent: one-owner-for-each-guarantee
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-31T20:00:09.026128Z
    reason: 'Build piece 1 landed on December 31, 2026 (yoyodyne-aknuu): the operator''s pause is now read where every paid call starts. This takes it out of what is not built, says what was built and which tests joined the suite, and names the one part of the ruling the code does not meet: a run that cannot read the pause fails instead of waiting. That becomes build piece 4. Nothing decided before changes. Read at main 0b0e602bb; no test was run.'
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-31T20:00:09.026128Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 450, for document-450.1 under the automatic approval policy
---
Part of: overview > checks > one-owner-for-each-guarantee

## What this decides

On December 15, 2026 the operator's assistant reproduced seven failures with temporary stores and simulated providers and GitHub responses, and the operator asked that its architectural findings come to the architect (yoyodyne-06qzw). This record judges each of the six findings against [the design for one owner for each guarantee](../designs/one-owner-for-each-guarantee.md) and the invariant recorded from it, and says which of the review's four proposals are adopted. It was first read against main at ed16704d.

The design holds. No finding needs a new guarantee for the whole system. Three showed building that was not finished, one showed a guarantee written too narrowly, and two showed a rule missing inside a single component.

## What is built

First read in the code on main at 069bf68f1 on December 30, 2026, with the test files of proposal 2 and the reading of spend in finding 6 read again at 87eb52385. Finding 3 was read again at 0b0e602bb on December 31, 2026, after build piece 1 landed. No test was run for either reading. All seven fixes landed in December 2026. Findings 2, 4 and 5 are built as written. Finding 1 is built for the dashboard, finding 3 for every paid call except for what a run does when the pause cannot be read, and finding 6 for the choice itself but not for all that is said about spend nobody could read.

Not built:

1. An approval typed as a message names a document by its number alone (finding 1): build piece 2 (yoyodyne-22jvc).
2. A run that cannot read the pause ends as failed instead of waiting (finding 3): build piece 4.
3. Account choice counts a run whose event log cannot be read as unknown, but does not name it (finding 6): build piece 3.
4. Status does not show that the week's spend total is incomplete, or which runs it leaves out (finding 6): build piece 3.
5. The kept spend totals themselves (yoyodyne-ifd.428.126.11), and the benchmark of routine work as run history grows (yoyodyne-ifd.428.126.10).
6. The suite of tests of the order of events is partly built. What it does not yet show, and the two reproductions still to join it, are under proposal 2 below.

## The rule all six share

The component that reserves, spends, decides or publishes checks the evidence it acts on at the moment it acts, under the same lock or in the same record write that carries out the act. A check the caller made earlier is advice, not permission: a conversation, a worker, an account or a commit can change between the two. When the evidence has changed, the owner refuses the act, says what changed, and says how to get a fresh decision. The design for one owner for each guarantee carries this as point 4 of its rule. It adds no new owner.

## Finding by finding

### 1. Operator approval (yoyodyne-dy31p)

A rule missing in one component. The approval of a waiting document found it by its write number alone, and a new conversation numbers its writes afresh, so an approval meant for one document could send another.

- Owner: the conversation's approval of a waiting write, in `internal/chat`, reading the waiting write the run store records (`runstate.PendingWrite`).
- Operation, where a page shows the document: an approval names the conversation, the write, and a digest of the exact text the operator was shown. It is carried out while the conversation is held, and is refused when any of the three differs from the write now waiting, telling the operator to look again. Built: `Session.DecideShownWrite`, with `PendingWrite.ShownDigest`.
- Operation, where the operator types the approval: a person cannot be asked to type a digest, so the number itself has to name one document only. No new write takes a number that any write of the same agent has had, in this conversation or in any it replaced, whether that write was decided, withdrawn, replaced or handed back. A typed approval of a number whose document no longer waits is then refused, and can never reach another document. Not built: `Session.DecideWrites` goes by the number, and `unusedID` avoids only the numbers of documents the conversation still holds, so the number of a document decided before the conversation was replaced can be used again.
- An answer given at the prompt that has just shown the document needs neither, because it is asked and answered in one act.
- Test: two conversations each hold a write with the same number; an approval shown for the first and given while the second is waiting is refused and nothing is sent for publication. The same holds after a restart. For the typed approval: a document is decided, the conversation is replaced, the new one writes documents, and the old number approves nothing.

### 2. Developer slots (yoyodyne-msvzi)

The rule was enough; the building was not finished. Guarantee 3 already says a reservation checks a place is free and records it as taken in the same act, and that a start refused after reserving gives the place back in the same act. Built, in `internal/runstate/adoption.go`.

- Owner: the run store's reservation, `Store.AdoptWithin` and the slot it takes up, under the reservation lock in `internal/runstate`.
- Operation: the slot a recovered run takes is written to that run's record, where every other reservation reads it, before the reservation lock is released. A recovery abandoned before the run is live gives the slot back through the run store, in the same write that records why it was abandoned.
- Test: with capacity one, a recovering worker paused after taking the slot and before its first save; a fresh start asked during the pause is refused. The recovery is then abandoned, and the fresh start gets the slot. The test runs twice, once with a second store opened over the same folder, as a second process would.

### 3. Paid calls (yoyodyne-rnjew, yoyodyne-2ulus, yoyodyne-aknuu)

The design needed amending, and was. Guarantee 4 named conversation turns and recovery acts, so routing could replace an eligible account with one whose budget is zero, and a fallback could start after a pause.

- Owner: `internal/budget`, through its one decision (`Decide`).
- Operation: every provider attempt, the first, a fallback or a retry, asks the budget immediately before the provider process is started, with the account that routing and fallback finally chose and with the pause read at that moment. Routing chooses an account; only the budget permits spending on it. The three rules stay three limits inside the one decision: a pause stops new work and new attempts but does not end an attempt already running; an account budgeted at zero is never charged for new work; the limit on a single call stays as configured.
- Built for the account: every provider request carries the question (`AskBudget`), and the one function that starts a process (`OSProcessRunner.Run` in `internal/execution`) refuses a call that did not ask, was refused, or asked for another account.
- Ruled on December 30, 2026: the pause is read inside the question every provider request already asks as its process starts, so no caller can leave it out. A pause that cannot be read refuses the call. A call refused for the pause has not failed: it uses up no attempt, repair or allowance, and is not recorded as an answer.
  - A run refused there waits for the pause to lift, exactly as it does when it reads the pause before an attempt. It does not end.
  - A round of document checks stops at the refusal. The documents not yet checked stay due, the last landing it finished with is not moved forward, and the first round after the pause lifts takes them all. A daily documents pass stopped this way is still owed that day.
  - The check of a whole epic stays owed and is asked once the pause lifts.
  - What each caller reads earlier stays, as advice: it saves preparing a call that would be refused.
- Built for the pause on December 31, 2026 (yoyodyne-aknuu), as ruled, but for the one part below. Whoever builds the question has to hand it a way to read the pause (`budget.AskFor`, `Config.AskBudget`), and `runstate.PauseOf` is that way. A refusal carries `budget.PausedError`, which each caller recognises with `budget.PausedBy` and treats as a call never started: no cost is recorded for it. A message reader refused this way gives back the start it had recorded, and a judgment of whether an item joins an epic stays owed.
- Not built: what a run does when the pause cannot be read. The call is refused, as ruled, and the run goes back to its own reading of the pause. That reading (`holdForOperator` in `internal/orchestrator`) returns the error, and the run ends as failed.
- Ruled on December 31, 2026: a run that cannot read the pause waits, as it does for a pause that stands, and reads it again at the same interval. Its record says that the pause could not be read, and why. It never ends for that reason, and it goes on as soon as a reading succeeds and finds no pause. A start or a continuation that cannot read the pause before it has claimed or taken up anything goes on refusing with the error, as it does today, because it leaves nothing stopped.
- Test: an eligible account is chosen and then replaced with one budgeted at zero before launch; the launch is refused with its reason and no provider process starts. A pause placed between a failed first attempt and its fallback stops the fallback. An attempt already running when the pause arrives finishes. For piece 1: with the pause on, each kind of caller asks to start a call and no process starts, and once it is lifted each does the work it owed, once. For piece 4: the pause's record becomes unreadable between a run's reading and its call; the run waits, starts no session, and finishes once the record reads again, having started one developer session and one review.

### 4. Merge decisions (yoyodyne-nad6x)

The rule was enough; the building was not finished. Guarantee 9 says a result read from the forge is recorded for the exact commit, and [integration requires revision-bound evidence](invariants/integration-requires-revision-bound-evidence.md) says the same for passing evidence. This record makes explicit that it holds for failures and cancellations too. Built, with its cases in `internal/orchestrator/mergequeueotherhead_test.go`.

- Owner: `internal/checks`, for what a result proves. The merge queue still reads forge results itself; moving that reading onto the checks component is item 16 of [the order of migration](../designs/guarantee-migration-order.md).
- Operation: the merge queue runs a check again, withdraws a candidate, or hands it back only on a result whose recorded commit is the candidate's commit. A result for any other commit is not evidence about the candidate, and the queue notes that it ignored it.
- Test: the forge returns a failure, and separately a cancellation, for an older commit beside a pass for the candidate; the queue takes no action against the candidate.

### 5. Reviews on a pull request (yoyodyne-r5gkq)

A rule missing in one component. It is not a guarantee for the whole system: one component reads a pull request's reviews for a merge a person takes, as [a merge by a person keeps review](human-merge-keeps-review.md) describes. Built, in `internal/runstate/forgefeedback.go`.

- Owner: the code that reads a pull request's reviews.
- Operation: the harness records each review it has handled by the forge's own identifier for that review, in the run's record through a narrow update under guarantee 1. A change request counts as handled only when its identifier is recorded. A time mark or the latest review seen is never the record.
- Test: a change request and a later ordinary comment arrive through the three feeds in every order, the comment first included; the change request is acted on exactly once, and again exactly once after a restart.

### 6. Reading old run history (yoyodyne-rin3i)

The rule was enough; the building was not finished. Guarantee 8 says routine reads use the index and that an unreadable record is reported and skipped. Account choice and the throughput reading read every record; both have moved onto the index and are off the list in `internal/runstate/boundedreads_audit_test.go`.

- Owners: the run store's index for which runs are live and which started inside the week; for now, the run store's reading of spend from the event logs of those runs (`ReadAccounts` in `internal/runstate`); later, `internal/cost`, once it keeps a spend total for each finished run under guarantee 8 (yoyodyne-ifd.428.126.11).
- Operation: account choice reads live runs from the index, and reads spend only from the event logs of runs the index shows as started inside the week. A record that cannot be read, and whose status does not say the run ended, is treated as live, and its account stays held, because ownership that is uncertain is treated conservatively. A record or event log inside the week that cannot be read has unknown spend: the total is marked incomplete and names the run, and status shows it. An incomplete total does not by itself stop account choice. An account whose known spend already reaches its limit is refused as before.
- Built: the reading, the held account, and a total that is marked incomplete and names each run whose record cannot be read. Not built: a run whose record reads but whose event log does not is counted as unknown and not named, and status shows nothing of an incomplete total, because account choice is the only code that asks for the reading and it does not look at that mark. Build piece 3 carries both.
- Test: with one finished record corrupted, an account is still chosen and the total says which run is missing; with one live record corrupted, that run's account stays held. For piece 3: with one event log corrupted, the total names that run, and status says the week's spend is incomplete and names it.

This fix did not wait for the kept totals. The fault it closes is that one unreadable record stopped every fresh start, and reading spend from the week's event logs through the index closes it.

## The four proposals

1. **Enforcement beside the act: adopted**, as the shared rule above. Responsibilities stay in their own packages.
2. **Tests of the order of events: adopted.** The seven reproductions belong to the suite of item 14 of [the order of migration](../designs/guarantee-migration-order.md) rather than to a suite beside it. A test joins the suite where it is, in its own component's package. It has to follow the suite's pattern: two stores over one folder, outside acts counted, and the same acts again after a restart. And a reader has to be able to find it as part of the suite: either its file's name begins with `orderofevents`, or the opening comment of `internal/runstate/orderofevents_test.go` names its file. The suite is partly built.
   - Joined: the reproductions for findings 2, 3 and 6, in the test files whose names begin with `orderofevents` in `internal/runstate`, `internal/chat` and `internal/orchestrator`, and the one for finding 5, in `internal/orchestrator/publicationtests/forgefeedbackorder_test.go`, which the opening comment names. The one for finding 2 is `internal/runstate/orderofevents_adoption_unix_test.go`; the opening comment does not name it, and its file name is what makes it part of the suite.
   - Joined with build piece 1: the pause coming on as a paid call is about to start, in three files named `orderofevents_pause_test.go`. The one in `internal/orchestrator` is for a run's developer and reviewer. The one in `internal/doccheck` is for a round of document checks and the daily documents pass. The one in `internal/cli` starts real processes, for a document check, the check of a whole epic, the judgment of whether an item joins an epic, and the reader of outside messages. The last two files also cover a pause that cannot be read.
   - Still to join: the reproductions for findings 1 and 4. Both exist and run as tests of their own component, in `internal/cli/dashboardacts_shown_test.go` and `internal/orchestrator/mergequeueotherhead_test.go`, but neither has such a name and the opening comment names neither. The one for finding 1 joins with build piece 2, which adds the typed approval beside it. The one for finding 4 joins with migration item 16, which moves the code it tests.
   - Not yet shown by the suite: that no permit for a heavy check is taken twice, which waits on migration item 6; that no check is launched outside the runner, which waits on migration item 15; and that a run waits out a pause it cannot read, which waits on build piece 4.
3. **Measuring routine work as history grows: adopted in part.** Counts of records opened go into routine tests in `make test`. The timing comparison at 100, 5,000 and 50,000 finished runs, with corrupt records and records written in an older format among them, is a separate benchmark, run when code that reads run history changes, and is not part of `make test`. Not built as described (yoyodyne-ifd.428.126.10).
4. **Retiring duplicate paths gradually: adopted.** It is the design's migration already: each fix moves its caller onto the owner and removes its entry from the audit list.

## Build pieces

1. **The pause is read where every paid call starts**, as finding 3 rules. Built on December 31, 2026 (yoyodyne-aknuu), but for the part piece 4 carries.
2. **A document's number is never used again** (yoyodyne-22jvc), as finding 1 rules. The conversation's record keeps what is needed to know the numbers used by the conversations it replaced, and new writes avoid them. Its test of the typed approval, and the existing test of the dashboard's approval, join the suite. About 150 to 300 changed lines with tests.
3. **An incomplete spend total names every run it leaves out, and status shows it**, as finding 6 rules. Status says that the week's spend by account is incomplete and names the runs. Alone it would be under about 150 changed lines and it changes the reading that the kept spend totals replace, so it is built in that item (yoyodyne-ifd.428.126.11) and not as one of its own. That item asks for both.
4. **A run that cannot read the pause waits**, as finding 3 rules. It changes the run's own wait for the pause in `internal/orchestrator`, and its test joins the pause tests there. Alone it is about 60 to 140 changed lines with tests, under the size a work item should have, so it is combined with other work on what a run waits for. It is not combined with pieces 2 or 3, which touch none of the same code.

None waits for another.

## Changes made elsewhere

The design for one owner for each guarantee carries the shared rule, the wider guarantee 4, the statement under guarantee 9 that failures and cancellations are bound to their commit, and the tests for guarantees 3 and 4. The invariant's wording on paid calls was changed with it. The rulings of December 30 and 31 ask for no new rule there: guarantee 4 already says each attempt reads the pause as it stands at that moment, and guarantee 8 already says an incomplete total names the run and that status shows it. The order of migration needs no new item either: its item 14 already says the suite is partly built and that the seven reproductions belong to it. What those two designs say is built about the pause is corrected in their own revisions.

## Alternatives rejected

- **New guarantees for approvals and for review handling.** Each has one component that acts; a guarantee for the whole system would add an owner where no copy exists.
- **Callers checking again before calling the owner.** That is a copy of the rule beside its component, which the invariant forbids.
- **Adding a reading of the pause to each caller that lacks one.** The next caller would leave it out again, which is how the document checks came to have none.
- **Letting a run fail when the pause cannot be read.** Nothing is wrong with the work, and a failed run needs somebody's decision before it goes on. Waiting spends nothing and mends itself once the record reads.
- **Refusing a typed approval and sending the operator to the dashboard.** The command line is a way he decides, and a number that names one document for good is enough to make it safe.
- **Dropping the promise that status shows an incomplete total.** An account can look further from its limit than it is when a run's spend is missing, and the operator would have no way to see it.
- **Counting a test as joined only when the opening comment names it.** A list kept by hand falls behind, as it did for finding 2, while a file's name is seen by anyone who searches for it.
- **Leaving the reproductions for findings 1 and 4 outside the suite for good.** The suite is where a reader looks to see that all seven failures stay fixed, and joining it moves no test out of its component's package.
- **One component that checks every decision is still current.** It would own unrelated policies, which the review's own constraints refuse.