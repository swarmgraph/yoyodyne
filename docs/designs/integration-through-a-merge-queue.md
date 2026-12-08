---
id: integration-through-a-merge-queue
kind: design
title: Integration through a merge queue
supports:
    - v1-goals
    - milestone-goals
covers:
    - internal/orchestrator/mergequeueadmission.go
    - internal/orchestrator/mergequeuecheckrerun.go
    - internal/orchestrator/mergequeuecheckstart.go
    - internal/orchestrator/mergequeueconfirm.go
    - internal/orchestrator/mergequeueconflicts.go
    - internal/orchestrator/mergequeuedocumentbatch.go
    - internal/orchestrator/mergequeuedriver.go
    - internal/orchestrator/mergequeueevidence.go
    - internal/orchestrator/mergequeuefindings.go
    - internal/orchestrator/mergequeuehandoff.go
    - internal/orchestrator/mergequeueheld.go
    - internal/orchestrator/mergequeuehold.go
    - internal/orchestrator/mergequeueidentical.go
    - internal/orchestrator/mergequeueinstall.go
    - internal/orchestrator/mergequeuelandedwith.go
    - internal/orchestrator/mergequeuelongwait.go
    - internal/orchestrator/mergequeuenote.go
    - internal/orchestrator/mergequeueorder.go
    - internal/orchestrator/mergequeueoutside.go
    - internal/orchestrator/mergequeuepromotion.go
    - internal/orchestrator/mergequeuequick.go
    - internal/orchestrator/mergequeuereadmit.go
    - internal/orchestrator/mergequeuerecovery.go
    - internal/orchestrator/mergequeueretire.go
    - internal/orchestrator/mergequeuereviewrouting.go
    - internal/orchestrator/mergequeuestopped.go
    - internal/orchestrator/mergequeuesummaries.go
    - internal/orchestrator/mergequeuetransfer.go
    - internal/orchestrator/mergequeuewait.go
    - internal/orchestrator/mergequeuewhole.go
    - internal/orchestrator/mergequeueworker.go
    - internal/runstate/mergequeue.go
    - internal/runstate/mergequeuecandidateentries.go
    - internal/runstate/mergequeuefailedcheck.go
    - internal/runstate/mergequeuegeneration.go
    - internal/runstate/mergequeuehold.go
    - internal/runstate/mergequeuelanding.go
    - internal/runstate/mergequeuerecords.go
    - internal/readmodel/mergequeues.go
    - internal/readmodel/mergequeuecandidates.go
    - internal/readmodel/mergequeuesteps.go
    - internal/ownership/queuemode.go
    - internal/config/mergequeuechecks.go
checked_at: 9b420e3d927995925e54f87d5f476d2915aee9f3
built: partly built
parent: merge-queue
status: active
revision: 20
changed:
    action: amended
    by: architect
    at: 2026-12-08T04:18:22.995715Z
    reason: 'yoyodyne-0w8p (documents epic yoyodyne-lssw): this design was about 75 KB below its header, over the 60 KB limit for its level. Its rules for landing through a GitHub pull request moved, unchanged, to merge-queue-landing-through-github, which landed on main at d1fb0871. This revision replaces each moved section with a short pointer to that design, keeping the headings because code comments cite them, moves the reviewer points for those rules out of the acceptance section since they now stand in that design, and drops from what this design covers the seven files that design now covers. It brings this design to about 48 KB and places it under the merge queue part, partly built: at main 9b420e3d the 16 MiB limit on the queue''s record is in the code, and the history files for ended entries were not found. No rule of the queue changes.'
approved:
    policy: approvals.designs
    revision: 20
    by: harness
    at: 2026-12-08T04:18:22.995715Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5565, for document-5565.1 under the automatic approval policy
---
# Purpose

Part of: merge-queue

This design serves the goal to isolate implementation in harness-managed worktrees and integrate successful work automatically, and the milestone goal that measures useful software per hour of the owner's attention ([milestone goals](../product/milestone-goals.md)): a queue that holds urgent code behind documents, or checks one change twice, spends developer time and his. It records integration through a merge queue (yoyodyne-ifd.429.22), the order the queue takes waiting entries in (yoyodyne-ifd.429.154, revised for yoyodyne-ifd.429.255 and for yoyodyne-ifd.429.320), and how a candidate of several entries is recorded (yoyodyne-ifd.429.267.1). The queue prevents the target moving between a change's final checks and its landing from invalidating that work. Landing several approved code entries in one candidate is [landing code changes together](landing-code-changes-together.md), which this design points to rather than restates.

The rules for a candidate that lands through a GitHub pull request are in [merge queue: landing through GitHub](merge-queue-landing-through-github.md): how its pull request is kept from being merged early, what happens when `main` moves after it was sent, when GitHub's required checks stand as the queue's full check (yoyodyne-ifd.429.160) with the trial of that on this repository, the forge-native queue, and why GitHub's own merge queue is not used. They moved there unchanged on December 7, 2026, when this design was split because it was over the size a document may be (yoyodyne-0w8p). Each moved heading stays below with a short pointer, because code comments cite those headings.

# Decision

Use one configuration switch, execution.merge_queue, default false. False preserves existing integration, including pre-publication replay and its checks and independent review. True admits approved changes to a durable queue and omits the harness's pre-publication replay. Existing integration and publishing approval policies still apply; enabling the queue grants no authority.

Provide a harness-run queue on every supported forge. Use a forge-native queue only when its adapter can establish and enforce the same checks and review bound to the candidate, as [merge queue: landing through GitHub](merge-queue-landing-through-github.md) describes. Queue availability alone is insufficient. Reject permanent dependence on GitHub's queue, checks bound only to a pull-request head, and a second switch controlling replay: each violates either portability, verification or the operator's one-switch decision.

# Durable admission and ownership

One queue exists per repository and target branch. Admission records an immutable entry identity and monotonically assigned order under a short lock on the queue's record. Deduplicate repeated admission of the same run and head. Record product, repository, work item title and identifier, run, publication, approved head, integration policy, chosen queue mode, admission time and predecessor order. Priority is not recorded at admission: it is read from the tracker each time the queue chooses, as the next section says.

Only one worker holds the lease that makes it the worker for that repository and target. This lease owns selection and candidate generation; it is separate from the existing target promotion lease. Checks and review run outside the promotion lease. The promotion lease covers only fresh target validation, the guarded mutation and its durable handoff. Never retain it through provider work or a long remote wait.

Queue waiting alone does not occupy a developer slot. Any developer or reviewer invocation uses its existing capacity and spending rules. That only one worker runs must not be implemented by permanently occupying a developer slot.

## A resolved change whose approval was of an earlier head

A change is admitted on the approval of its exact head, with one exception, which decision 4 of [approved changes that no longer merge](approved-changes-that-no-longer-merge.md) makes: a resolution of a conflict that the harness found confined to the conflicting files is admitted on the approval of the head it resolves. These rules hold for it:

- the entry records two heads: as its approved head, the head the reviewer approved, with that review; and as its resolved head, the commit the developer's session produced; and it records the comparison that found the resolution confined;
- the exception is for the run that earned the approval and for no other run;
- the candidate is built from the resolved head, and wherever this document speaks of an entry's admitted head, the resolved head is meant where there is one;
- two admissions of the same run are the same admission only where both heads agree;
- nothing shows the resolved head as approved until the candidate's own review approves it, and the landing needs that review and the candidate's checks as every landing does;
- a resolution the harness did not find confined, or whose comparison could not be made, is admitted only once it has been reviewed itself.

The two new fields are left out where an entry has no resolved head, so entries already recorded are read as they are. A build that does not know the fields refuses to write the record rather than writing it without them.

## The size of the queue's record

On November 25, 2026 the record for `main`, which keeps every entry ever admitted, reached 1,048,576 bytes, the limit it shared with other records. From then on no approved change could be admitted, code or document. Two rules keep that from happening again:

- **A limit of its own.** The queue's record has a limit of 16 MiB, used wherever that record is written or read, and no other record's limit changes. An admission that would pass it is refused with the size and the limit named, and the record stays as it was. The item giving the record this limit (yoyodyne-32of.5) builds it.
- **Ended entries move to a history.** Once the record passes 1 MiB, the next admission first moves ended entries, earliest first, until the record is under 512 KiB or no ended entry is left. An entry has ended when its landing is recorded complete, when a later entry of the same run supersedes it, or when it was handed back or released and its run has ended. A waiting entry, and one being checked, reviewed or landed, is never moved. Moved entries go, unchanged, into history files beside the record, one for each calendar month in which entries are moved. A history file that would pass 16 MiB is continued in a second file for that month.

The history keeps the guarantees the record gives:

- the move is made under the record's lock; the history file is written and confirmed saved first, and the record after it, so a crash between the two leaves an entry in both and never in neither;
- an entry in both places with the same contents is one entry, and the next move completes it; with different contents it is an error that names the entry, and nothing is admitted or moved until it is settled;
- the record keeps the next order to assign, so an order in the history is never assigned again;
- the order, predecessor, place and superseding checks are made over the record and its history together when an admission moves entries, and over the record alone otherwise, where a predecessor, or an entry superseded, that the record does not hold must be earlier than the entry that names it;
- an admission whose run has no entry in the record looks for the run's newest entry in the history before deciding it is the run's first, so a run continued long after its entry ended still names the entry it supersedes;
- every reader that reports past entries, the daily wait figures among them, reads the history as well, and an unreadable history file is reported as unread and never as empty. An unreadable history file stops only the admissions that must read it: one whose run has no entry in the record, and one that would move entries. The refusal names the file and spends no repair attempt.

The records kept beside each entry, of its candidates and its landing, stay where they are.

yoyo doctor and the factory health check report the record once it passes 4 MiB, naming its size and how many of its entries have ended. Passing 4 MiB means the move is not keeping up, and it leaves time to act before admission stops.

Alternatives rejected: only raising the limit, because the record is written whole at each admission and would fill again; deleting ended entries, because they are the history of every attempt to land a change; moving entries by age alone, because an entry can wait for days and must stay; one history file without limit, because it would meet the same fault later; moving only an unbroken run of the oldest entries, because one old entry whose run never ended would keep everything after it.

Build work: two pieces, each built and checked on its own.

1. The limit of 16 MiB for this record (yoyodyne-32of.5). It lands outside the queue, because the full record refuses it too.
2. The history files, the move, the readers that read them, and the report at 4 MiB. It is queued like any other change.

Admitting a confined resolution is built with build piece 4 of approved changes that no longer merge.

A reviewer can check:

- a record of more than 1 MiB whose size is under 16 MiB is admitted to and read back, and one that would pass 16 MiB is refused with its size and limit named and the earlier record unchanged;
- an admission with the record past 1 MiB moves only ended entries, unchanged, and leaves every waiting entry and the next order as they were;
- a crash after the history is saved and before the record is loses no entry and admits nothing twice;
- a run whose ended entry is in the history, admitted again, names that entry as the one it supersedes;
- an unreadable history file refuses only the admissions that must read it, naming the file, and the daily figures say it was unread;
- a confined resolution is admitted with both heads and the comparison recorded, its candidate is built from the resolved head, and no surface shows that head as approved before the candidate's review;
- a resolution not found confined is refused admission until it is reviewed.

# The order the queue takes entries in

The operator directed that priority 0 code goes ahead of documents, and on November 27, 2026 that the queue lands approved changes in the backlog's order: priority first, then placement, then approval time (yoyodyne-ifd.429.320). On November 20, 2026 ordinary code waited a median of 7.9 hours in the queue, and four of the five entries handed back that day were conflicts found only after that wait (yoyodyne-ifd.429.255). The rules were being applied as written. The cause was that every document took a whole landing of its own and every document went ahead of ordinary code: that day documents and priority 0 code together arrived about as fast as the queue lands one candidate, about one every 22 minutes, so ordinary code moved only when the age rule took it. The order below lands waiting documents together, and a document never starts ahead of code that was already waiting when the document was admitted.

On November 27, 2026 about six hours of approved changes were waiting, so nearly every entry had waited four hours or more, and the age rule this order then began with decided every choice: the queue landed oldest first. The two entries the operator's next day's items depended on, queue entries 890 and 891, stood 14th and 15th, and all four developer slots stood empty for about five hours behind them. Those figures are the work item's account; the queue's records were not read for this revision. The age rule is removed.

The queue chooses its next candidate each time it builds one, never at admission, so a priority changed after admission counts. Each time it reads an entry's priority and placement it keeps them, with the time it read them, for use only when the tracker cannot be read, as the further rules below say. It chooses by these rules, the first that applies deciding:

1. Removed. This was the age rule, which sent any entry waiting four hours or more first, oldest first, whatever its priority. The other rules keep their numbers, so the records of earlier choices, and anything that names a rule by its number, read the same as before.
2. Priority 0 code entries.
3. Then the waiting document entries that were admitted before every code entry still waiting, landed together as one candidate, as the next subsection says. A document entry admitted after a code entry that is still waiting is not taken under this rule: it waits until that code has landed or left the queue. When the last candidate to land was a document candidate and an entry under rule 4 or rule 5 is waiting, this rule is passed over for that one choice, so a document candidate never lands twice in a row while ordinary code waits.
4. Then the other code entries, by priority, highest first.
5. Last, code entries whose work item's priority cannot be read now and was never read before, in admission order.

Within rule 2, and within each priority under rule 4, an entry whose work item the Lead Product Manager placed first goes ahead of the others, earliest placement first, as [placing an item first](placing-an-item-first.md) records that placement; the rest follow in admission order. A change joins the queue when its approval is recorded, so admission order is the order of approval. The placement is read from the tracker at the moment of choosing, like the priority, so placing an item first after its entry was admitted counts at the next choice. Placement never lifts an entry into a higher rule, and never stops a candidate already being checked.

Documents sit after priority 0 code and never start ahead of ordinary code that was already waiting when they were admitted, whatever priority that code carries. Ordinary code admitted after a document does not hold it back, so a document waits at most for the code that was there before it. This is the rule of [design document upkeep](design-document-upkeep.md), section 5, and decision 2 of [documents and code in one merge queue](../decisions/documents-and-code-in-one-merge-queue.md), and this section is where the whole order is stated: a document landing must never delay a code change that was already waiting. A document candidate carries the entries of several items at once, so no one priority describes it; and the development manager's decompositions wait on documents, so a document is not held behind code that arrives after it.

With the age rule gone, an entry of low priority waits for as long as higher priority code keeps arriving. That is the backlog's order, the same order in which work is started, and only the Lead Product Manager changes it, by raising a priority or placing an item first. So the queue does not reorder a long wait itself. Once an entry has waited 24 hours since admission, the harness files one report for the Lead Product Manager naming the entry, its work item, its priority and how long it has waited; she raises its priority, places it first, or leaves it. The report is filed once for each entry and is not repeated while it waits.

An entry is a document entry when every path its candidate changes against its recorded base lies under `docs/product`, `docs/designs` or `docs/decisions` or their directory indexes: the same test that chooses its checks below. Every other entry is a code entry. The recorded kind of an entry never decides which it is, and no document entry has a place beside priority 0 code, whoever wrote it. Because this test reads only paths, it holds whether or not the tracker can be read.

The order chooses the first entry of a code candidate. Which further code entries share that candidate, and the place of the parts of a code candidate that failed and was split, are [landing code changes together](landing-code-changes-together.md)'s to say.

## Waiting documents land together

A document candidate carries the waiting document entries together, not one at a time:

- it takes at most eight entries: entries whose items were placed first, earliest placement first, then the rest in admission order;
- an entry whose addition would take the candidate past the reviewer's size limit on a change, as [review size limits](../decisions/review-size-limits.md) records that limit, is passed over and waits for the next document candidate, and later entries that fit are still added, as [landing code changes together](landing-code-changes-together.md) passes over such an entry for code; the candidate always takes its first entry, so an entry passed over leads the next document candidate;
- no two entries in one candidate change the same file; the later one waits for the next document candidate;
- the entries are applied in that order on the target as it stands; an entry that conflicts with the target is handed back exactly as it would be alone;
- the candidate changes only document paths, so it runs the declared document checks once, as the section on the harness-run queue below says, and one independent review judges the candidate, each entry against its own work item;
- if a check fails or the reviewer refuses, each entry is then tried as a candidate of its own, in the same order, and only an entry that fails alone is handed back; the others are charged no repair;
- one landing records every entry in it, each entry's run and item are confirmed landed by that merge, and the cost of the checks and the review is charged to the entries in equal shares, as the subsection on a candidate of several entries below says;
- where landing goes through a pull request, the candidate's pull request names each entry and its work item.

The record of each choice names every entry passed over for the size limit, as it names every other entry passed over.

This is separate from the batched pull request route for a team branch in [integrating to a local branch](integrating-to-a-local-branch.md). That route lands through people's review, on another branch, at people's pace; tying the two together would make this queue wait on people.

Alternatives rejected: stopping the candidate at the first entry that would pass the size limit, because one large document would then hold back every smaller one behind it, and document and code batches would follow different rules for the same limit.

## What the order costs

With code arriving at no more than about two entries an hour, the queue keeps up, and ordinary code waits a median of about one to two hours whatever its priority. Above that rate the queue lands about as many entries an hour whatever the order, and the order decides only who waits: priority 0 code lands first, a document lands once the code that was waiting when it was admitted has landed, code admitted after waiting documents waits for at most one document candidate, higher priority code lands before lower, and the lowest priority code waits longest, which the report at 24 hours brings to the Lead Product Manager. Adding landings is the queue's pace, as [merge queue pace](merge-queue-pace.md) and [landing code changes together](landing-code-changes-together.md) describe, not its order.

## Further rules

Six further rules hold whatever the order says:

- nothing already being checked or reviewed is stopped for a later entry that ranks higher; the order chooses only the next candidate;
- an entry whose work item depends on another admitted entry's work item waits until that one lands, wherever it ranks;
- checking one entry ahead, below, takes the next candidate in this same order;
- when the tracker cannot be read at the moment of choosing, that choice uses the priority and placement last read for each entry, under the same rules as if they had just been read; an entry with none remembered goes under rule 5, in admission order. The record says the tracker could not be read, and names the entries ordered by remembered values and when each value was read. The dependency rule above uses the dependencies last read in the same way;
- a code entry that was handed back because it conflicted with the target at landing, and has since been brought up to date and admitted again, takes the next candidate alone, ahead of every numbered rule above. Where two such entries wait, the one handed back first goes first, each judged by the last time it was handed back for a conflict, as decision 1 of [approved changes that no longer merge](approved-changes-that-no-longer-merge.md) orders them. Three of the rules before this one still hold over it: it stops no candidate already being checked, it waits for an admitted entry its item depends on, and it goes in no document candidate. This rule is for code entries only. A document entry whose publication conflicts goes back to the role that wrote it, as [approved changes that no longer merge](approved-changes-that-no-longer-merge.md) says, and takes no next turn: when that role writes the document again, the new entry is chosen under the numbered rules like any other document entry. How long the repair of a conflicting code entry waits before it is brought up to date is that design's to say, not this one's;
- while a code entry handed back for a conflict holds files, the queue chooses no other waiting entry that changes any held file. Which returned change holds, which files it holds and for how long, and when the hold ends, are decision 2 of [approved changes that no longer merge](approved-changes-that-no-longer-merge.md). Four kinds of entry are never held: a returned change that has rejoined the queue, the one the hold is for included; an entry the held change's work item depends on, directly or through the items of other entries in the queue; priority 0 code; and an entry whose files cannot be read, which the record names. Every other entry is held, however long it has waited, so the order passes over a held entry and takes the next; a held document entry is left out of the document candidate and waits for the next one, and the rest of the batch goes on. The hold stops no candidate already being built, checked or reviewed, and checking one entry ahead never takes a held entry. The files of an entry are the paths its change modifies, adds, deletes or renames against its recorded base, worked out by the harness from Git. The list of returned changes and the holds are worked out from the run records each time the queue chooses and are never stored apart from them; a returned change whose hold record cannot be read holds nothing.

Each choice is recorded: the candidate chosen and every entry in it, the rule that chose it and why, whether a placement decided it, whether remembered priorities or placements were used and for which entries, whether rule 3 was passed over because the last landing was a document candidate, whether the entry was chosen as one brought up to date after a conflict, the entries it passed over, and, where a hold stood, each held entry, the change it is held for, the shared files and the latest time the hold ends. yoyo status and the dashboard show every waiting entry in this order, each with its place, the rule that puts it there, whether a placement put it ahead, its priority and how long it has waited; each held entry with the change it is held for, the shared files and the latest time the hold ends; and each returned change waiting to hold with the change ahead of it that it waits for and the files they share. Each day the queue's own records give the median and longest wait from admission to landing for each kind of entry: priority 0 code, other code, and documents.

A reviewer can check:

- a priority 0 code entry admitted after waiting document entries is chosen before them, and no document entry is chosen with the priority 0 code;
- no entry is chosen for how long it has waited: an older entry of lower priority is chosen after a newer one of higher priority;
- waiting document entries land as one candidate of at most eight, within the review size limit, with no two changing the same file;
- a document candidate that fails a check or review is split, each entry is tried alone, and only an entry that fails alone is handed back, with no repair charged to the rest;
- a document entry admitted after an ordinary code entry that is still waiting is not chosen while that code waits, whatever its priority; a document entry admitted before every waiting code entry is chosen ahead of ordinary code admitted after it;
- after a document candidate lands, the next choice takes ordinary code where any waits, unless rule 2 applies;
- a priority raised after admission changes the next choice;
- within priority 0 code, and within each priority of other code, an entry whose item was placed first is chosen ahead of an older unplaced one; two placed entries go in the order they were placed; a placement made after admission changes the next choice; and a placement never lifts an entry into a higher rule;
- once an entry has waited 24 hours, exactly one report is filed for the Lead Product Manager naming the entry, its item, its priority and its wait, and none is filed again while it waits;
- a candidate already being checked is not stopped when a higher entry arrives;
- an entry whose item depends on another admitted entry's item waits for it;
- with the tracker unreadable, an entry last read as priority 0 is chosen ahead of an older entry last read as priority 1, and an entry with no priority ever read goes last among code, in admission order;
- the record of a choice made with the tracker unreadable says so and names the entries ordered by remembered values;
- whether an entry is a document or code is decided by its paths, the same with the tracker readable or not;
- a code entry brought up to date after a conflict at landing is chosen next, alone, ahead of priority 0 code, and the record says it was chosen for that reason;
- of two such code entries, the one whose last handing back for a conflict came earlier is chosen first, whichever was first admitted;
- such an entry still waits for a candidate already being checked and for an admitted entry its item depends on;
- a document entry whose publication conflicted is never chosen by that rule, and a later entry for the same document is chosen under the numbered rules;
- while a returned change holds files, no other waiting entry that changes any of them is chosen, however long it has waited, and entries that share no held file go on being chosen;
- a rejoined returned change, an entry the held change's item depends on, priority 0 code and an entry whose files cannot be read are never held, and the record names an entry whose files could not be read;
- a held document entry is left out of the document candidate and the rest of the batch lands;
- a hold stops no candidate already being built, checked or reviewed, and checking one entry ahead never takes a held entry;
- every choice is recorded with its rule, every entry in it, the entries passed over and each held entry with its change, files and latest end time, and status and the dashboard show every waiting entry with its place, the rule that puts it there, whether a placement put it ahead, its priority, its wait and the same holds;
- the daily wait figures for each kind of entry are read from the queue's records, not estimated.

Build work: the pieces listed as 8, 9, 10 and 11 under the pieces of work below. Keeping the last read priority, placement and dependencies for each entry and using them when the tracker cannot be read is built by the item fixing that ordering (yoyodyne-ifd.429.252). The next turn for a code entry brought up to date after a conflict is built by the item for it (yoyodyne-32of.3). The hold, with the list of returned changes and the start of the attempt to bring a change up to date, is built by the item for it (yoyodyne-32of.4), which changes the code that made an attempt wait for entries ahead rather than adding beside it. Removing the age rule, the report at 24 hours and showing each waiting entry's place and why are built by the item for landing in backlog order (yoyodyne-ifd.429.320), which changes the code piece 9 built rather than adding beside it. That item and the hold change the same choosing code, so they land one after the other. A document never starting ahead of code already waiting is built by the scheduled document pass (yoyodyne-ihd7.5), in the same choosing code; at main 7398b1fe it is there.

Alternatives rejected: fixing the order at admission, because a priority raised while an entry waits would be ignored; keeping an age rule that sends any long wait first, because on November 27, 2026 it turned the whole queue into oldest first and held the operator's urgent work behind it; keeping the age rule only within one priority, because within a priority entries already go in approval order, so it would only let an old unplaced entry pass one the Lead Product Manager placed first; a longer age limit, because it fails the same way once the queue holds more work; moving a long wait forward in the queue itself, because the order the work is pulled in is the Lead Product Manager's, so the queue reports a 24 hour wait to her instead; letting documents take turns with code, a document candidate at every other landing while ordinary code waits, because a document then went ahead of waiting priority 1 code at every other landing and delayed code for a document, as decision 2 of [documents and code in one merge queue](../decisions/documents-and-code-in-one-merge-queue.md) says; holding a document behind code admitted after it as well, because documents are what the development manager's decompositions wait on, and a steady arrival of code would then hold them without limit; giving documents the priority of their items, because one document candidate carries the items of several; keeping a place for the architect's oldest document beside priority 0 code, because a document now waits only for the code that was there before it; a separate queue for documents, because two queues landing on one target would need two promotions at once, which [one promotion per target branch](../decisions/invariants/one-promotion-per-target-branch.md) forbids; a command that moves a queue entry forward, because the order the work is pulled in is already the Lead Product Manager's to set by placing an item first, and a second way to move an entry would let the queue order and the backlog order disagree; falling back to admission order whenever the tracker cannot be read, because that let a priority 1 entry pass two priority 0 fixes (yoyodyne-ifd.429.252), against the operator's direction that urgent code goes first; stopping the queue until the tracker can be read, because tracker reads are often slow and the queue would stand still each time; giving a document entry brought up to date the next turn as well, because no developer rewrites a document, so a conflicting document goes back to its writer and a new entry for it is ordinary document work; letting a code entry brought up to date wait its turn under the numbered rules, because main would move again under it and the same conflict would come back; ordering two such code entries by first admission, because the design for approved changes that no longer merge orders returned changes by when they were handed back, and two designs ordering the same entries differently would leave the builder to choose; leaving the hold to that design alone, with no rule here, because this order would then choose the very entries the hold keeps back; keeping holds in the queue's own record, because a hold kept apart from the run records could outlive the change it is for.

An earlier revision of this design rejected landing code entries together until the queue's pace had been measured. That rejection is lifted by [landing code changes together](landing-code-changes-together.md), because on November 27, 2026 landing, not development, had become the limit.

# Harness-run queue

Process entries in the order the previous section gives. Construct a candidate in a checkout the harness manages from the current authoritative target and the admitted head. Keep the source branch and original approval evidence intact. Record a generation containing the exact target base, contributing heads in order, candidate commit, content fingerprint and check configuration.

Run deterministic checks and obtain an independent reviewer verdict on that exact candidate, except where the next subsection but one lets the approval of a head with identical files stand as that verdict. Which checks run follows what the candidate changes:

- a confirmed document's entry, whose candidate changes nothing against its recorded base outside `docs/product`, `docs/designs` or `docs/decisions` and their directory indexes, runs the project's declared `document_checks`, as rule 3 of [the document landing route](document-landing-route.md) says, and so never the race check; a project that declares no `document_checks` runs its configured checks whole;
- every other entry, including a run that brings in [pinned outside files](pinned-outside-files.md), runs the configured checks whole, unless GitHub's required checks stand in for them as [merge queue: landing through GitHub](merge-queue-landing-through-github.md) says.

Where [the merge queue pace design](merge-queue-pace.md) declares which checks a candidate runs, that declared list is what the configured checks mean here. An entry recorded as a document whose candidate changes any other path is checked like every other entry. The evidence is bound to the exact candidate and to the digest of the check set that ran, so a pass of the document checks never counts for a candidate that changes code.

The checks and the review run side by side on the candidate, not one after the other. A failing check stops the review. What each costs is charged to the entry's own run and work item, never to the queue; for a candidate of several entries, to their runs in equal shares, as the subsection on such a candidate says.

A check that the machine running it ended, rather than one that failed on its own, is run once more on the same candidate. If it is ended a second time, the entry is withdrawn from the queue with a report naming that check, and no repair attempt is spent.

After a restart, checks that passed on a generation are kept for that same generation only where the record holds both the candidate commit and the check set's digest. Where either is missing, every check runs again.

Original head approval authorizes admission. It authorizes a different combined revision only where that revision's files are identical to the files of the head the reviewer approved, as the next subsection says; every other candidate earns its own review. Missing or incomplete checks and verdicts receive no credit.

Alternatives rejected: running the race check on every document candidate, because the landing route ruled it out and it would put document landings back behind code work; letting the entry's recorded kind choose the checks, because what a candidate changes is the fact and the kind is only a label.

## A candidate whose files are identical to the approved head

On November 28, 2026 the architect ruled, for the item letting the queue skip review of a candidate with identical files (yoyodyne-ifd.429.327), that the exact candidate revision which [integration requires evidence bound to the revision](../decisions/invariants/integration-requires-revision-bound-evidence.md) speaks of is the candidate's content: its tree, the files the commit carries, and not the commit itself. A candidate built on a target that the approved head already contains carries exactly the files of that head. Its commit differs only in its parent, its time and its message, and no reviewer judges any of those, so a second review of the same files could find nothing the first did not. The item's account counts about 44 such second reviews a week.

These rules hold:

- a candidate of one entry whose tree is identical to the tree of the head the reviewer approved is not reviewed again, and that approval is recorded as the candidate's review;
- the evidence names the run whose review is reused, the approved head and its tree, the candidate commit and its tree, and the reviewer session that approved, and says the review was reused because the two trees are identical;
- the harness compares the two trees from Git when it builds the candidate, and again under the promotion lease immediately before landing; a candidate whose tree differs at either comparison earns its own review;
- the configured checks, or GitHub's required checks where they stand in for them, still run on the candidate commit; reusing the review changes nothing about them;
- an entry with a resolved head, the confined resolution of a conflict, is never covered: its approval was of an earlier head whose files differ, so its candidate is reviewed itself, as the subsection on a resolved change says;
- a candidate of several entries is never covered, because its files differ from those of every head approved;
- a review that is missing, refused, or recorded without the tree it judged is never reused.

Alternatives rejected: reading the exact candidate revision as the exact commit, because it protects nothing the tree does not and buys a second review of unchanged files; reusing the approval where only the change's own difference matches, because the same difference on another base can behave differently, and the whole tree is what lands; comparing the trees only when the candidate is built, because the candidate could be built again before it lands.

Build work: built by the item for it (yoyodyne-ifd.429.327). The code that reuses the approval was not read for this revision.

A reviewer can check:

- a candidate of one entry whose tree equals the approved head's tree lands with that approval recorded as its review, naming the run, both heads, both trees and the reviewer session;
- a candidate whose tree differs by any file is reviewed itself;
- the trees are compared again immediately before landing, and a difference found then sends the candidate to review;
- the checks run on a candidate whose review was reused;
- a confined resolution and a candidate of several entries are always reviewed themselves.

## A candidate of several entries

Document candidates, and code candidates under [landing code changes together](landing-code-changes-together.md), carry several entries, so a candidate's generation holds a list of entries rather than one. Until now it named a single entry, and a developer run counted 238 places outside tests that read it (yoyodyne-ifd.429.267.1). This is how such a candidate is stored and read:

- **The list.** Each generation records its entries as an ordered list, in the order they are applied on the target. Each item of the list names the entry, its run, its work item and the head applied, which is the resolved head where the entry has one.
- **The single field stays.** The generation's existing single entry field is kept and always holds the first entry of the list, so code that only names one entry, such as a status line or a log, keeps working. Code that decides what lands, what is confirmed, what is charged or what is handed back reads the list.
- **Records written before this change.** A generation with no list is read as a list of one: the entry its single field names, with that entry's admitted head. Nothing rewrites old records, in the queue's record or in its history files.
- **A record that does not hold together.** A generation whose list is empty, or whose first entry differs from its single field, is an error naming the generation. The queue does not land that candidate, and the record of the next choice names it.
- **One entry.** A candidate of one entry is written with a list of one and behaves exactly as today.
- **Landing.** The landing is recorded first on the generation, with the merge commit and every entry; then on each entry's run, with the merge commit and the other entries landed with it; then each entry's work item is confirmed. These are separate writes and no order makes them one. After a restart the queue reads the generation's landing and completes any run or item that does not yet record it, and never lands the candidate again.
- **Cost.** What the candidate's checks and review cost is divided equally among its entries' runs. Where it does not divide exactly in the smallest unit the cost is recorded in, the remainder goes to the first entry, so the shares add up to the whole. A candidate of one entry is charged whole, as today.
- **Older builds.** Every part of the product moves onto a new build together, so no build that does not know the list runs beside one that does. Candidates of more than one entry are built only once this piece has landed.

Alternatives rejected: a separate batch record pointing at one generation for each entry, because two records would have to be kept in step through every crash; replacing the single field and rewriting the records already written, because those records now also live in history files and a rewrite could lose an attempt; shares weighted by the size of each change, because nothing measured says size predicts what checks and review cost, and one share each is what the work asks for.

A reviewer can check:

- a generation of three entries records them in order, each with its run, item and head, and its single field names the first;
- a generation written before this change is read as one entry with its admitted head, and no old record is rewritten;
- a generation with an empty list, or a list whose first entry differs from the single field, is not landed and is named in the next choice's record;
- a landing of three entries records the merge commit on the generation and on all three runs, each naming the other two, and confirms all three items;
- a restart after the generation records the landing and before every run does completes the rest without landing again;
- the cost of a three entry candidate is charged in three equal shares that add up to the whole, and a one entry candidate is charged whole.

Before promotion, acquire the target promotion lease and reread the target and applicable holds, directives, dependencies and approval policy. Promote only if the target still equals the recorded base and the candidate's checks and review are valid for it, and, where its review was reused for identical files, its tree still equals the approved head's. Use compare and swap or an equivalent protected publication operation; never force the target. Target movement invalidates the generation and its checks and review. Construct and verify a new generation without charging a repair merely for drift.

For a protected target, land through its authorized pull request path and follow the confirmed remote result locally by fast forward. For an unprotected target, retain the existing local promotion and publication authority. Neither path may rewrite an authoritative branch or bypass repository protection.

## A candidate's pull request cannot be merged before the harness is done

Moved unchanged to [merge queue: landing through GitHub](merge-queue-landing-through-github.md) on December 7, 2026: a candidate's pull request opens as a draft, and only the harness marks it ready, in the same step as the merge (yoyodyne-ifd.429.224).

## When main moves after a candidate was sent to GitHub

Moved unchanged to [merge queue: landing through GitHub](merge-queue-landing-through-github.md) on December 7, 2026: the merge is asked for only after reading `main` at the candidate's recorded base, and a moved `main` withdraws and rebuilds the candidate (yoyodyne-ifd.429.241).

# Checking one entry ahead

While a candidate is being checked, the queue may build the next entry's candidate on top of the current candidate and check it at the same time. That second candidate lands only if, when its turn comes, the target equals the base it was built on. Otherwise it is built again on the target as it stands and checked again, and the entry is not charged a repair for it.

No entry is checked ahead where landing goes through a pull request. GitHub lands a merge commit above the candidate, so the next candidate's base is never the target that results, and checking ahead there would spend checks that never count. Checking ahead helps only a project that lands locally.

# GitHub's required checks as the queue's full check

Moved unchanged to [merge queue: landing through GitHub](merge-queue-landing-through-github.md) on December 7, 2026: under checks on CI, the required GitHub checks on the exact candidate commit stand as the queue's full check, and the local run keeps only the quick checks GitHub does not run (yoyodyne-ifd.429.160). Its build pieces are pieces 3 to 7 below.

## Why this way out of the slow queue

Moved unchanged to [merge queue: landing through GitHub](merge-queue-landing-through-github.md) on December 7, 2026 (yoyodyne-ifd.429.199).

## The trial on this repository

Moved unchanged to [merge queue: landing through GitHub](merge-queue-landing-through-github.md) on December 7, 2026, with its build piece.

# Forge-native queue

Moved unchanged to [merge queue: landing through GitHub](merge-queue-landing-through-github.md) on December 7, 2026: what an adapter must expose before a forge's own queue may be used, and the harness-run queue otherwise.

# GitHub's own merge queue

Moved unchanged to [merge queue: landing through GitHub](merge-queue-landing-through-github.md) on December 7, 2026: with execution.merge_queue true the target branch must not require GitHub's merge queue, and the harness holds waiting changes, naming the setting, rather than replaying them (yoyodyne-jj8).

# Merging with the switch off

With execution.merge_queue false, integration is the existing path, and it still guards against the target moving between the final checks and landing:

- the approved change is replayed onto the current target, and configured checks and an independent review run on the replayed revision;
- promotion happens under the target promotion lease, with compare and swap against the target the replay was built on, so a moved target sends the change back to replay instead of landing;
- a merge through the forge names the exact reviewed commit, and the forge refuses it if the pull request's head has moved, so nothing other than the reviewed revision is merged.

On GitHub, the target branch's protection should require the configured checks and require a branch to be up to date before merging. yoyo doctor reports either one missing, naming the setting, and the harness never changes it. A missing setting does not stop integration, because the lease and the pinned merge still hold; it is reported so a person can add the forge's own guard as well.

# Failure, withdrawal and continuation

Distinguish candidate conflict or failing work from infrastructure refusal, target failure, target drift and unreadable evidence. A file annotation is evidence, not sufficient proof of causation. Reuse target-failure work and existing triage records rather than creating duplicate repairs.

Before rewriting a queued head, handing it to repair or transferring queue mode, establish that its previous merge authority was withdrawn. Reuse the existing disable-auto-merge plus dequeue operation. On ambiguous withdrawal, read queue and merge state before proceeding. A request already landed goes to completion reconciliation, not replay.

Preserve the same run and its artifacts on a recoverable stop. Reuse supported integration continuation where its preconditions hold. Record the refusal and next mover when continuation is not yet possible. Apply existing finite retry and continuation budgets durably; restarts and mode changes do not reset them. Genuine candidate changes re-earn checks and independent review.

# Crash recovery and disabling

Persist intended mutations before requesting them, with pinned identities or idempotency keys. After restart, observe target, publication and queue state before repeating a mutation. Separate tracker, run, queue and docket writes require explicit partial-handoff reconciliation; no ordering makes them an atomic transaction. Uncertain saves require durable readback. A missing worker does not authorize deleting useful preserved work.

Disabling the switch blocks new queue admissions. Entries already admitted drain in their recorded mode; disabling does not silently transfer or re-arm them. An explicit transfer first establishes withdrawal from the old mode, preserves ordering and history, then earns fresh checks and review on a new candidate. New integration uses the existing replay path when the switch is false.

# Existing mechanisms and acceptance

The target promotion lease and shared build cache are reused. Post-landing checks supplement verification but do not replace the checks and review on the candidate before landing. Existing publication reconciliation, withdrawal, integration continuation, ownership resolution and recovery bounds remain the mechanisms for their respective duties.

Verification must cover two concurrent admissions, competing workers, target movement during checks and review, candidate or configuration changes, restart before and after each remote mutation, uncertain saves, partial tracker/run writes, confirmed withdrawal, queue drops and timeouts, target failures, exhausted budgets, protected targets, grouped forge candidates, and disable/drain/transfer behavior. Assert that the landed revision is the checked and reviewed candidate, no stale verdict authorizes a new generation, and neither duplicate execution nor lost preserved work follows a restart.

Verification must also cover the order: every point in the list a reviewer can check under [the order the queue takes entries in](#the-order-the-queue-takes-entries-in), which is the one statement of what the order must do; and every point in the list a reviewer can check under the subsection on a candidate of several entries.

And the running of checks:

- checks and review run at once, a failing check stops the review, and both are charged to the entry's run and item;
- a check ended by the machine running it is run once more, and a second ending withdraws the entry with a report naming the check and spends no repair;
- after a restart, passed checks are kept only where commit and check set digest are both recorded;
- a candidate checked ahead lands only on the base it was built on, is rebuilt without charge otherwise, and nothing is checked ahead where landing goes through a pull request.

What a reviewer checks of GitHub's required checks as the full check, and of GitHub's own merge queue, is listed in [merge queue: landing through GitHub](merge-queue-landing-through-github.md).

And the switch off:

- a change lands only as the replayed, checked and reviewed revision; a moved target sends it back to replay; a merge naming a reviewed commit is refused when the pull request's head has moved;
- yoyo doctor reports a target branch that does not require the configured checks or an up to date branch, and changes nothing.

# Pieces of work this implies

The development manager owns decomposition and the Lead Product Manager owns admission and order; this document creates no work items. These are pieces each of which can be built and checked on its own:

1. The order's first form: choosing the next entry by priority and age, with the tracker read at choosing time. Its age rule has since been removed, by piece 11.
2. Recording each choice, and showing the waiting order and the rule for the first entry on yoyo status and the dashboard.
3. Reading GitHub's required checks for the exact candidate commit, with the workflow file digests and the base recorded, and counting them as the full check only when every condition [merge queue: landing through GitHub](merge-queue-landing-through-github.md) names holds.
4. Under checks on CI, the local run dropping to the quick checks, the review running beside the wait, and a failing required check stopping the review.
5. A required check never started, cancelled or skipped: one request to run it again, then the full local checks, with the reason recorded and no repair spent.
6. After a merge, confirming the first parent and the files, and the critical report when either differs.
7. This repository's CI workflow: each job's first step passing at once for a pull request that changes only documents, with no path filter.
8. Document entries landing together: one candidate of at most eight document entries within the review size limit, no two changing the same file, the document checks and one review run once, a failed candidate split so each entry is tried alone and only the one at fault handed back, and the landing recorded on every entry with its cost shared.
9. The order's revised rules: priority 0 code with no document beside it, rule 3 passed over after a document landing while ordinary code waits, and each choice recording every entry in it and whether rule 3 was passed over. This piece also built an age rule, which piece 11 removes.
10. The daily figures of median and longest wait from admission to landing for priority 0 code, other code and documents, read from the queue's own records and shown on yoyo status and the dashboard.
11. Landing in backlog order (yoyodyne-ifd.429.320): the age rule removed from the code piece 9 built, with the other rule numbers kept; placement within each priority of other code; one report for the Lead Product Manager once an entry has waited 24 hours; and yoyo status and the dashboard showing every waiting entry's place, rule, placement, priority and wait.
12. A candidate of several entries (yoyodyne-ifd.429.267.1): the ordered list of entries on each generation beside the kept single field, old generations read as a list of one, the landing recorded on the generation and every entry's run and completed after a restart, and the cost charged in equal shares. Pieces 8 above and the pieces of [landing code changes together](landing-code-changes-together.md) use it, and it is built once.

Landing several code entries in one candidate adds three pieces of its own, listed in [landing code changes together](landing-code-changes-together.md): choosing the entries that share a candidate under a setting, one candidate of several code entries checked, reviewed and landed, and splitting a failed candidate.

# Evidence and publication limits

Inspected queuedchecks.go, integrationresume.go and internal/publish/checks.go in full at 1c880b64631b. The existing forge check reader queries pull-request-head checks and is not a check reader for a native queue's candidate. Existing withdrawal disables auto-merge and dequeues. For the order's revision (yoyodyne-ifd.429.255), internal/orchestrator/mergequeueorder.go was read at d581db8fb016 and applies the earlier five rules as written. This document was read whole at 9f30f5c2a0ba before this revision. The count of 238 places reading a candidate's single entry comes from the developer run recorded on yoyodyne-ifd.429.267.1; the code that stores candidates was not read for this revision. The November 27, 2026 figures come from the account on yoyodyne-ifd.429.320, not the queue's records. The code that chooses queue mode (yoyodyne-ifd.429.59.3), the doctor and status checks and the code that reads GitHub's checks today were not read for this revision, so how much of the reading of required checks already exists is not established. V1's relevant integration sections are reconciled under yoyodyne-ifd.437.33. This design does not claim implementation, successful checks or completion of the parent work item.

For the split of December 7, 2026 (yoyodyne-0w8p), this document was read whole at main 9b420e3d. At that commit `internal/runstate/mergequeue.go` holds the 16 MiB limit on the queue's record, the orchestrator holds a generation's list of entries, the holds and the report after a long wait, and no history file for ended entries was found; so this design is partly built. That is a search for each, not a full reading of the code.