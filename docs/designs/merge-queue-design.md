---
id: merge-queue-design
kind: design
title: 'The merge queue: admission, the order, candidates, checks, landing, and approved changes that no longer merge'
supports:
    - v1-goals
    - milestone-goals
    - operations-goals
covers:
    - internal/orchestrator/mergequeue*.go
    - internal/runstate/mergequeue*.go
    - internal/readmodel/mergequeue*.go
    - internal/ownership/queuemode.go
    - internal/config/mergequeuechecks.go
    - internal/orchestrator/confinedresolution.go
    - internal/runstate/confinedresolution.go
    - internal/runstate/conflictwait.go
    - internal/runstate/landingattempts.go
    - internal/orchestrator/conflictmodel.go
    - internal/config/conflictmodel.go
    - internal/runstate/conflictmodel.go
checked_at: 4dd2b31eb848b69c646f37762b11463c2cf074ac
built: partly built
parent: merge-queue
status: active
revision: 5
changed:
    action: amended
    by: architect
    at: 2027-01-01T07:18:11.541617Z
    reason: Section 3 said all code admitted before a document holds it back. At main 4dd2b31eb848 code held for a returned change, or waiting on another queue entry's item, does not, unless every entry not held is waiting on another, as documents-and-code-in-one-merge-queue records. No ruling about the queue changes.
approved:
    policy: approvals.designs
    revision: 5
    by: harness
    at: 2027-01-01T07:18:11.541617Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 186, for document-186.1 under the automatic approval policy
---
# The merge queue

Part of: overview > merge-queue

Where a project switches the merge queue on, an approved change is not landed by its run. It waits in the harness's queue for its target branch, and the queue builds, checks, reviews and lands it on the target as it stands. This design states every decision about that queue that still applies: how a change is admitted, the order the queue takes waiting changes in, which changes share a candidate, which checks a candidate runs, how it lands, what happens when it fails, and how an approved change that no longer merges gets back onto the target with as little spending as possible. For how the code does each of these today, read [the merge queue part](../parts/merge-queue.md).

It serves the goal to isolate implementation in managed worktrees and integrate successful work automatically, the milestone goal that measures useful software for each hour of the owner's attention, and the goal that spend follows the work ([milestone goals](../product/milestone-goals.md)). It keeps the goal that every change is reviewed, by a role that did not write it, before it is integrated: every commit that lands is checked and independently reviewed as exactly that commit, as [integration requires evidence bound to the revision](../decisions/invariants/integration-requires-revision-bound-evidence.md) requires.

## Where this came from, and what stays elsewhere

This design merges four designs, under merging the designs into one per subject (yoyodyne-lssw.3): integration through a merge queue (first written for yoyodyne-ifd.429.22), how the merge queue lands more than one change an hour (yoyodyne-ifd.429.132), getting an approved change that no longer merges back onto main (yoyodyne-ifd.429.294), and landing several approved code changes in one candidate (yoyodyne-ifd.429.317). Every rule they held that still applies is stated here. The four are retired into the history folder once every link to them points here, and each names this one.

The merge listed five designs and left the list for the architect to confirm. Two related designs are not merged:

- [The document landing route](document-landing-route.md) is about how a confirmed document is written, held, sent and published, and it is filed under the writing and publishing part. The queue uses one thing from it: the declared document checks, rule 3 there. It stays where it is.
- [Merge queue: landing through GitHub](merge-queue-landing-through-github.md) holds every rule for a candidate that lands through a GitHub pull request: draft pull requests, a moved target after the candidate was sent, GitHub's required checks standing as the full check, a forge's own queue, and why GitHub's own merge queue is not used. It was split out on December 7, 2026 because the queue's design was over the size a design may be, and merging it back would put it over again. This design points to it wherever a rule differs on that path.

Three records this design applies are unchanged: [documents and code stay in one merge queue](../decisions/documents-and-code-in-one-merge-queue.md); [one promotion per target branch](../decisions/invariants/one-promotion-per-target-branch.md); and [the stopped runs design](stopped-runs-design.md), which owns what happens to a run whose change the queue hands back, including the three attempts at a conflict.

## 1. The switch, admission, and who owns the work

One setting, `execution.merge_queue`, default false, decides how a project integrates. False keeps the existing path, section 8. True admits approved changes to a lasting queue and drops the harness's replay before publication. The approval policies for integrating and publishing still apply; switching the queue on grants no authority.

The harness runs the queue itself on every supported forge. A forge's own queue is used only where its adapter can enforce the same checks and review bound to the candidate, as [merge queue: landing through GitHub](merge-queue-landing-through-github.md) says; a forge offering a queue is not enough. Rejected: depending on GitHub's queue for good, checks bound only to a pull request's head, and a second setting for the replay, because each breaks portability, verification, or the operator's decision to have one switch.

**Admission.** There is one queue for each repository and target branch. Admission records, under a short lock on the queue's record, an entry that never changes and an order number that only grows. Admitting the same run and head twice is one admission. The entry records the product, repository, work item and its title, run, publication, approved head, integration policy, the queue mode chosen, admission time and the entry before it. Priority is not recorded: it is read from the tracker each time the queue chooses, section 3.

**One worker.** Only one worker holds the lease that makes it the worker for a repository and target, and that lease is separate from the target's promotion lease. Checks and review run outside the promotion lease, which covers only reading the target afresh, the guarded change to it and the record of handing over. It is never held through provider work or a long wait on a remote. Waiting in the queue holds no developer slot. Any developer or reviewer session the queue starts uses its ordinary capacity and spending rules, and the single worker is never built by keeping a developer slot taken.

**A resolved change whose approval was of an earlier head.** A change is admitted on the approval of its exact head, with one exception, section 4.4: a resolution of a conflict that the harness found confined to the conflicting files is admitted on the approval of the head it resolves. The entry then records the head the reviewer approved as its approved head, with that review; the commit the developer's session produced as its resolved head; and the comparison that found it confined. The exception is for the run that earned the approval and no other. The candidate is built from the resolved head, and wherever this design speaks of an entry's admitted head, the resolved head is meant where there is one. Two admissions of a run are the same only where both heads agree. Nothing shows the resolved head as approved until the candidate's own review approves it. The two fields are left out where there is no resolved head, so older entries read as they are, and a build that does not know them refuses to write the record rather than dropping them.

## 2. The size of the queue's record

On November 25, 2026 the record for `main`, which keeps every entry ever admitted, reached the 1 MiB limit it shared with other records, and from then on nothing could be admitted. Two rules keep that from happening again.

- **A limit of its own.** The queue's record has a limit of 16 MiB wherever it is written or read, and no other record's limit changes. An admission that would pass it is refused, naming the size and the limit, and the record stays as it was.
- **Ended entries move to a history.** Once the record passes 1 MiB, the next admission first moves ended entries, earliest first, until the record is under 512 KiB or none is left. An entry has ended when its landing is recorded complete, when a later entry of the same run supersedes it, or when it was handed back or released and its run has ended. An entry waiting, or being checked, reviewed or landed, is never moved. Moved entries go unchanged into history files beside the record, one for each month in which entries are moved, continued in a second file for that month where one would pass 16 MiB.

The history keeps the record's guarantees. The move is made under the record's lock; the history file is written and confirmed saved first, then the record, so a crash between them leaves an entry in both and never in neither. An entry in both with the same contents is one entry, and the next move completes it; with different contents it is an error naming the entry, and nothing is admitted or moved until it is settled. The record keeps the next order to assign, so an order in the history is never given again. An admission whose run has no entry in the record looks for the run's newest entry in the history before deciding it is the run's first. Every reader of past entries, the daily wait figures among them, reads the history too, and an unreadable history file is reported as unread, never as empty. It stops only the admissions that must read it, names the file, and spends no repair attempt. The records kept beside each entry, of its candidates and its landing, stay where they are.

`yoyo doctor` and the factory health check report the record once it passes 4 MiB, naming its size and how many of its entries have ended, because that means the move is not keeping up.

Rejected: only raising the limit, because the record is written whole at each admission and would fill again; deleting ended entries, because they are the history of every attempt to land a change; moving entries by age, because an entry can wait for days; one history file without limit; and moving only an unbroken run of the oldest entries, because one old entry whose run never ended would keep everything after it.

## 3. The order the queue takes entries in

The operator directed that priority 0 code goes ahead of documents, and on November 27, 2026 that the queue lands approved changes in the backlog's order: priority first, then placement, then approval time (yoyodyne-ifd.429.320). The queue lands one candidate at a time; a candidate carries one entry or, under section 5, several. The queue chooses its next candidate each time it builds one, never at admission, so a priority or placement changed after admission counts at the next choice. The one exception is an entry already being checked or reviewed: where the target moves under it and its candidate is built again, the new candidate keeps the entries the old one carried that still wait, and does not take the sharing the order would choose fresh. The first rule that applies decides:

- **A change brought up to date after a conflict** goes first, alone, ahead of every numbered rule, as section 4.1 says.
- **The parts of a code candidate being split** go next, one after another, as section 6.3 says.
1. Removed. This was a rule that sent any entry waiting four hours or more first, oldest first. On November 27, 2026 it turned the whole queue into oldest first and held the operator's urgent work behind it. The other rules keep their numbers, so earlier records that name a rule by its number read the same.
2. Priority 0 code entries.
3. Then the waiting document entries admitted before every code entry still waiting that could be chosen, landed together, section 5.1. A document entry admitted after such a code entry is not taken under this rule until that code has landed or left, or can no longer be chosen. Code held for a returned change, section 4.2, or waiting on another queue entry's item cannot be chosen, and so does not hold a document back; where every entry not held is waiting on another, those waiting entries count as ones that could be chosen. Wherever this design speaks of code waiting ahead of a document, it means code that could be chosen in this sense. When the last candidate to land was a document candidate and an entry under rule 4 or 5 waits, this rule is passed over for that one choice, so documents never land twice in a row while ordinary code waits.
4. Then other code entries, by priority, highest first.
5. Last, code entries whose item's priority cannot be read now and was never read before, in admission order.

Within rule 2, and within each priority under rule 4, an entry whose item the Lead Product Manager placed first goes ahead, earliest placement first, as [placing an item first](placing-an-item-first.md) records it; the rest follow in admission order, which is the order of approval. Placement never lifts an entry into a higher rule and never stops a candidate already being checked.

Documents sit after priority 0 code and never start ahead of ordinary code that was already waiting, and could be chosen, when they were admitted; code admitted after a document does not hold it back. This is the rule of [design document upkeep](design-document-upkeep.md), section 5, and decision 2 of [documents and code stay in one merge queue](../decisions/documents-and-code-in-one-merge-queue.md): a document landing never delays a code change that was already waiting and could have landed, and a document is not held behind code that arrives after it, because the development manager's decompositions wait on documents.

**Which entries are documents.** An entry is a document entry when every path its change touches against its recorded base lies inside the document homes the configuration names (the product specifications, designs and decisions, invariants included), the parts folder, the guides folder or the history folder, or is the overview's one file. Every other entry is a code entry. One test decides this for the order and for the checks a candidate runs, section 7.1, and it reads only paths, so it holds whether or not the tracker can be read. The kind an entry was recorded as never decides it. (Earlier revisions named only the three document homes; the code has decided by the wider list since the parts, guides and history folders joined the document route.)

**A long wait.** With the age rule gone, a low priority entry waits for as long as higher priority code keeps arriving. That is the backlog's order, which only the Lead Product Manager changes. Once an entry has waited 24 hours since admission, the harness files one report for her naming the entry, its work item, its priority and its wait, and does not repeat it while the entry waits.

**Rules that hold whatever the order says.**

- Nothing already being checked or reviewed is stopped for a later entry that ranks higher.
- An entry whose work item depends on another admitted entry's work item waits until that one lands, wherever it ranks, unless every entry not held is waiting in this way; they are then chosen by the order, because nothing else could break the ring.
- When the tracker cannot be read, the choice uses the priority, placement and dependencies last read for each entry, each kept with the time it was read; an entry with none goes under rule 5. The record says the tracker could not be read and names the entries ordered by remembered values. The queue never stops to wait for the tracker, and never falls back to admission order, which once let a priority 1 entry pass two priority 0 fixes (yoyodyne-ifd.429.252).
- While a returned change holds files, section 4.2, no other waiting entry that changes a held file is chosen.

**Each choice is recorded**: the candidate and every entry in it, the rule that chose it and why, whether a placement decided it, whether remembered values were used and for which entries, whether rule 3 was passed over, the entries passed over with the reason, and each held entry with the change it is held for, the shared files and the latest time the hold ends.

Rejected: fixing the order at admission; keeping an age rule in any form, because within a priority entries already go in approval order and across priorities it undoes the backlog's order; the queue moving a long wait forward itself, because the order work is pulled in is the Lead Product Manager's; documents taking turns with code, because a document then went ahead of waiting priority 1 code at every other landing; holding a document behind code admitted after it; giving a document the priority of its items, because one document candidate carries several; a separate queue for documents, because two queues on one target would need two promotions at once; and a command to move a queue entry, because placing an item first already does that and a second way would let the two orders disagree.

## 4. An approved change that no longer merges

On November 23, 2026 the queue handed back 29 entries between midnight and 10:20 PST, 21 of which no longer merged; repairs and the reviews after them cost about $86 of $384.52 that morning, by the operator's assistant's count. Four items handed back more than once showed why: the change rejoined at the end of the line and conflicted again hours later; other changes to the same files landed meanwhile; and each repair was reviewed twice. On November 25, 2026 the operator directed: once a change is brought up to date, it should be merged as soon as possible, and nothing should need bringing up to date several times.

A returned change, below, is a code change handed back for a conflict, and only a conflict, that has not yet landed. It stops being one when it is put to the development manager, when its run ends, or when its candidate fails a check or its review. A document whose publication conflicts is not one: it goes back to the role that wrote it, as the document landing route says, and its next entry is ordinary document work, because no developer rewrites a document.

### 4.1 It takes the queue's next turn

A returned change that rejoins takes the next candidate, alone, ahead of every other waiting entry, priority 0 code and documents included. Where several wait, the one handed back earliest goes first, by its latest hand back for a conflict. It still stops no candidate already being checked, waits for an admitted entry its item depends on, and earns its checks and review on the exact revision that lands. It goes ahead of priority 0 code because that costs the urgent code one landing, while going behind can cost another attempt, review and wait.

The turn is kept through any repair made before the change rejoins, and spent when its candidate is built. If that candidate conflicts, the new hand back gives a new turn. If it fails a check or its review, the change was at fault, and it rejoins under the ordinary order. A check that failed only with the change merged onto the target, while the target alone passed it, is the exception: section 4.7 gives the run one attempt of its own before any repair. A repair the development manager decides after a fourth conflict makes it a returned change again, with the time of her decision as its hand back.

### 4.2 Entries changing the same files are held while it is brought up to date

**The list.** All returned changes stand in one list, worked out from the run records each time the queue chooses and never stored. The harness takes one change at a time: the earliest handed back, by its latest hand back for a conflict, among those whose dependencies among the returned changes are already taken; where every change left depends on another one left, the earliest of them all. A change's dependencies are the returned changes its item depends on, directly or through other entries' items in the queue. So there is always one order, and no ring.

**Who holds.** Each hand back for a conflict gives a change two hours of holding. A returned change with time left holds every file its change touches, unless a change ahead of it in the list that also has time left shares any of those files, whether that one is holding or itself waiting. So one returned change at a time holds a file, and the first in the list with time left always holds. The two hours run only while it holds, and a second spell after the same hand back goes on from what the first used. The files held are fixed at the hand back; a file that only the resolution changes is not held.

**What the hold does.** The queue does not choose another waiting entry that changes a held file. Entries sharing no held file go on landing. Never held: a returned change that has rejoined, the one the hold is for included; an entry the held change's item depends on; priority 0 code, because a hold can last through a whole developer session; and an entry whose files cannot be read, which the record names. How long an entry has waited does not exempt it, so one hold adds at most two hours to its wait. A held document entry is left out of the document candidate and the rest of the batch goes on. The hold stops no candidate already being built, checked or reviewed, and checking one entry ahead never takes a held entry. An entry's files are the paths its change touches against its recorded base, worked out by the harness from Git.

**When the hold ends**: at the first of the change landing, being handed back again for any reason, being put to the development manager, its run ending, its two hours used, or another returned change sharing its files and with time left coming to stand ahead of it. A change handed back again for a conflict takes its new place with two new hours. When its hours run out, it keeps its next turn but makes nothing else wait. When a change that came to stand ahead ends it, it keeps its turn and waits to hold again with the time it has left; an attempt already running goes on, because what it spent would be lost.

**When the attempt starts.** Once the change holds its files, ahead of fresh work, as work on a kept change does. While holding it waits only for a candidate on the same files already being built, checked or reviewed when the hold began, or chosen since because the hold does not stop it, and for a waiting entry its item depends on that touches the same files. If the two hours run out first, it starts then. A wait holds no developer slot and spends nothing, and the run's record and `yoyo status` name what it waits for. The attempt starts from the target as it then stands; where the change now merges cleanly, no developer session starts, and it rejoins with the same approved head, its turn and its hold, using none of its attempts.

### 4.3 Up to three attempts, each in a fresh session

A run gets up to three attempts to bring a conflicting change up to date, one for each hand back for a conflict, and a fourth conflict stops the run as about the work. That rule, with its count kept across restarts and new builds and none of it charged as a repair attempt, is [the stopped runs design](stopped-runs-design.md)'s. Each attempt after the first records the commit on the target it conflicted with and why the hold did not prevent it, for the development manager to read.

Each attempt starts a new developer session rather than resuming the long one, because after hours in the queue the provider no longer keeps the old session's text and resuming pays to send it all again. The session is given the work item with the goals and invariants a run always gets, the approved change as a diff with the reviewer's approval, the conflicts as Git leaves them, and the commits on the target since the change's base that touch the conflicting files. It is told to resolve the conflicts, keeping what each side does, and to change nothing else unless the code would not otherwise build or pass its tests. Every session that wrote or resolved the change is recorded as an author, and no reviewer may be any of them.

### 4.4 A resolution confined to the conflicting files is reviewed once, as the candidate

The harness, never the developer, compares the resolved change with what Git gives by merging the approved head onto the same target. The resolution is confined when every file outside the conflicting ones is exactly as that merge leaves it.

- **Confined.** Once the checks made before review pass, it rejoins with no review in between. The queue's candidate is then reviewed whole by an independent reviewer, who is also given the conflicts and how each was resolved.
- **Not confined, or the comparison could not be made.** It is reviewed before it rejoins.
- **Anything else that approved the head by name**, such as a person's approval the project requires or an acceptance of a protected path, is earned again on the new head.

If the candidate's review refuses it, it is handed back as any refused candidate is, and this exception is not used again for that run.

### 4.5 Small conflicts may be tried on the cheaper model

`execution.conflict_resolution_model` names a kind of model, cheaper or stronger, as [reducing what the factory costs](reducing-what-the-factory-costs.md) describes. Unset, the default, an attempt asks for the model the run would have asked for anyway. Set, it applies only to a run's first attempt at a conflict where: the conflicts lie in at most three files and 200 conflicting lines, counted from what Git named; the item has no high risk label and is priority 1 or lower, an unrecorded priority counting as 0; the run has not moved to the stronger model; and the run is a code run whose model was not chosen some other way (not a document or outside file, not routed to a slot's own endpoint, not on another backend, not matched by `execution.developer_models`). A second or third attempt asks for the run's own model. A conflict is not a failure of the work, so it never moves a run to the stronger model, and a run already on it stays on it. The choice is written on the run beside the attempt, with its reason, so a resumed attempt asks for the same model. With the cheaper kind named, eligible attempts alternate cheaper and stronger, cheaper first, for 20 attempts, then ask for the cheaper; a defect found after landing that is traced to a cheaper resolution ends the trial at once. The development manager keeps the cheaper model only where cost for each landed change falls and candidate reviews refuse no more often.

### 4.6 Work on the same files

[Central code stays shared](../decisions/entanglement-and-merge-affinity.md) already has the development manager link items expected to change the same files, and nothing is added to it. Each week the files named in the most hand backs, with their items, are shown to her.

### 4.7 A check that fails only on the merged copy

When a configured check fails on a code candidate after the reruns of section 7.3, and the same check passed on the target alone at the candidate's base, the change passed on its own base and the target passes too: only the two together fail, because the target moved under the change while it waited. That is the same event as a change that no longer merges, so the run gets one attempt to bring its change up to date before it is handed back for repair. The item for check failures on the merged copy (yoyodyne-ifd.429.179) built this on December 25, 2026, in `internal/orchestrator/mergequeuecheckcatchup.go`.

- **What the attempt is given.** The run is put back at its developer step with the failing check, its failing tests and the end of the check's output as what it works from, written to its record before any developer session starts. Its change is moved onto the target and handed, with the failing check, to the session that wrote it, because what has to change is the change's own code, which that session knows.
- **What it costs the run.** The attempt is charged neither as a repair attempt nor as a new run, and one made again after a restart is not counted again.
- **Where it goes next.** The change is checked and reviewed again and rejoins under the ordinary order. It is not a returned change: it takes no next turn and holds no files. The next turn and the hold exist because the November 23 count showed conflicts recurring; nothing yet shows that a check failing on the merged copy does.
- **Once a run.** A second hand back of this kind finds the attempt used and goes back to the run for repair as before, with its stop saying so. A hand back where the check also failed on the target alone, or for anything other than such a check, never gets it. A check that fails, or a review that refuses, after the attempt goes round the repair loop under the run's repair attempts, and a run with none left stops for the development manager.
- **When it waits.** The attempt waits, holding no developer slot, while another process holds the run, the main checkout has uncommitted changes, or no developer slot is free, and is made once that clears. The maintenance pass keeps the checkout and the branch of a run whose change waits in the merge queue, however long it waits, until the change lands, the run is stopped, or the queue has finished handing the change back (yoyodyne-von5x, `awaitsItsArtifacts` in `internal/orchestrator/converge.go`). Where the run's record says its checkout was already removed, as an older build's maintenance pass could leave it, the checkout is rebuilt from the run's branch at its approved head before the attempt starts. That record is all the attempt goes by: a checkout deleted by hand is not on it, so this step does not rebuild one.

### Who owns it, and restarts

The harness owns a returned change from the hand back until it lands or is put to the development manager. Each hand back's time, the count of attempts, each start and end of a hold, the attempt's start, the turn and whether it is spent, and the comparison are written to the run's record before the step they decide, so a restart reads them and goes on. The two hours are counted through a restart. A wait whose record cannot be read ends and the attempt starts, because starting costs one attempt and never loses work; a change whose hold record cannot be read holds nothing.

## 5. Which entries share a candidate

### 5.1 Waiting documents land together

A document candidate takes at most eight document entries: those whose items were placed first, earliest placement first, then the rest in admission order. It passes over, to lead or join the next document candidate, an entry that would take it past the reviewer's size limit on a change, as [review size limits](../decisions/review-size-limits.md) records it, and an entry changing a file another entry in it already changes. It always takes its first entry. The entries are applied in order on the target as it stands, and one that conflicts with the target is handed back exactly as it would be alone. The record of the choice names each entry passed over and why.

This is separate from the batched pull request for a team branch in [integrating to a local branch](integrating-to-a-local-branch.md), which lands at people's pace; tying the two together would make this queue wait on people.

### 5.2 Code entries land together

`execution.merge_queue_code_batch` is the most code entries one candidate carries: a whole number from 1 to 8, default 4, held in code as [limits held in code](../decisions/limits-held-in-code.md) records, and a value outside it refuses the configuration naming the setting and its range. At 1 the queue takes one code entry at a time.

The queue chooses the first entry by the order, then adds waiting code entries in the order the same rules would choose them next, until the candidate holds the setting's number. It passes over, to wait for a later candidate: a document entry; an entry changing a file an entry in the candidate already changes; one that would pass the review size limit; one whose item depends on an item not yet landed, the candidate's own included; a held entry; one whose files cannot be read; and any non priority 0 entry when the first is priority 0. A change brought up to date after a conflict, and an entry in a split still running, never share with a new entry. Passing over never moves the first entry, and the record names each entry passed over and why.

Why 4: a candidate that passes lands four changes for one check and one review; one failing entry among four costs at most five candidates where one at a time costs four. Eight would let a failure cost up to seven candidates and ask one review to judge eight changes.

## 6. A candidate's record, and when it fails

### 6.1 A candidate of several entries

Each candidate's record, which the code calls a generation, names the exact target base, the contributing heads in order, the candidate commit, a fingerprint of its content and the check configuration, and lists its entries in the order they are applied, each with its run, work item and the head applied. The single entry field kept from before always holds the first entry of the list, for code that only names one; code that decides what lands, is confirmed, is charged or is handed back reads the list. A record with no list reads as a list of one, and nothing rewrites old records. A record whose list is empty, or whose first entry differs from the single field, is an error naming it: that candidate is not landed, and the next choice's record names it.

The landing is recorded on the candidate's record with the merge commit and every entry, then on each entry's run with the merge commit and the entries landed with it, then each item is confirmed. These are separate writes; after a restart the queue completes whatever run or item does not yet record the landing, and never lands the candidate again. What the checks and review cost is divided equally among the entries' runs, any remainder in the smallest unit going to the first, so the shares add up. Where landing goes through a pull request, it names each entry and its work item.

### 6.2 When a candidate fails

A failing check first gets the reruns any candidate gets, section 7.3. Then:

- **A document candidate** that fails a check or is refused is split into its entries, each tried alone in the same order; only an entry that fails alone is handed back, and the rest are charged no repair. Document checks are cheap, so trying each alone costs little.
- **A code candidate whose review refuses named entries** hands those back as refused, and the rest are built again without them and checked and reviewed afresh.
- **A code candidate that fails a check, or is refused as a whole,** is cut into two parts in its order, the first taking the larger half when the number is odd. Each part is built on the target as it stands at its turn and checked and reviewed afresh; a part that passes lands, and a part that fails is cut again. Only an entry that fails on a candidate of its own is handed back, and only then is a repair charged. Where every part passes, everything lands, and the record says the failure did not repeat and names the check. Where two entries fail only together, the second part is built on a target already holding the first, so the failure shows there, on the entry that fails on the target as it now is.

Halving costs about two candidates each time the number of entries doubles; trying each code entry alone would cost a full check for each.

### 6.3 The order while a split runs, and a restart

The parts of a split take the next candidates one after another, ahead of numbered rules 2 to 5, so changes already checked once are not sent back behind new work; a change brought up to date after a conflict still goes ahead of them. A part never takes a new entry; an entry superseded or withdrawn leaves its part, and an empty part is dropped; an entry a new hold covers leaves its part and waits in the order; and a moved target rebuilds a part with no repair charged.

Before the first part is built, the split is written on the failed candidate's record: the parts in order and why it was split. A save whose result is uncertain is read back. After a restart the queue goes on with the first part neither landed nor handed back. If the split record cannot be read, its entries return to waiting, nothing is charged, and the next choice's record names it.

## 7. Checking, reviewing and landing a candidate

### 7.1 Which checks a candidate runs

- A document candidate, by the test in section 3, runs the project's declared `document_checks`, as rule 3 of [the document landing route](document-landing-route.md) says, and never the race check. A project that declares none runs its configured checks whole.
- Every other candidate, including a run that brings in [pinned outside files](pinned-outside-files.md), runs the checks the project declares for the queue with `merge_queue_checks`, whole, on exactly the candidate commit; a project that declares none runs its configured checks whole. Where GitHub's required checks stand as the full check, the quick local checks and those required checks take its place, as [merge queue: landing through GitHub](merge-queue-landing-through-github.md) says.

The evidence is bound to the exact candidate and to the digest of the check set that ran, so a pass of the document checks never counts for a candidate that changes code.

**The race check.** This repository declares format, vet and `make test` for the queue and leaves the race check out. The race check runs instead in the developer's run on the packages the change touches and those depending on them, recorded against the approved head, and on main every four hours whenever main has moved: both are guarantee 9 of [one owner for each guarantee](one-owner-for-each-guarantee.md), which also says how a failure on main is reported. At admission, where Go code changed and the approved head has no passing race result, the queue adds its narrowed race check, named by `merge_queue_race_check`, to that candidate's run, unless one of GitHub's required checks is the race check and so covers the candidate itself. So no change with Go code lands without a race check on its own code. The risk accepted is that a race appearing only when two changes combine can reach main and sit there until the next run on main. It was accepted because the race failures counted in November looked like timing under load, the race detector cannot see the sharing between processes where the harness's real trouble has been, and the race check cost more than half of each code candidate's time. If a real race is found that only the check on a combined change would have caught, the race check goes back on the queue's list. When the local full race check at landing may be left out is case 2 of [the race check on a merge candidate](checks-design.md#the-race-check-on-a-merge-candidate) in the checks design; while the queue is on, it is not brought back.

### 7.2 Checks and the review run side by side

Both are bound to the same commit, so neither waits for the other. A queue running its whole list locally starts both at once. Where GitHub's required checks are used, the candidate is pushed for them as its quick checks start, and the review starts once the quick checks pass. A failing check ends the candidate and stops a review in progress, whose spend is recorded against the candidate; a refusing review ends it the same way. A candidate lands only with every check it owes passed and the review approving. What each costs is charged to the entries' runs and items, never to the queue.

### 7.3 Checks ended by the machine, and restarts

A check that the machine running it ended, rather than one that failed, is run once more on the same candidate. Ended a second time, the entry is withdrawn with a report naming the check, and no repair attempt is spent. After a restart, checks that passed are kept for the same candidate only where the record holds both its commit and the check set's digest; otherwise every check runs again. A result is never kept for a new candidate merely because the change is the same and the target moved; that is the case the queue exists to check. Guarantee 9 allows keeping one only where the project's analyser says, with complete evidence, that nothing the check covers changed, and the queue uses that rule once it is built and adds none of its own.

### 7.4 A candidate whose files are identical to the approved head

On November 28, 2026 the architect ruled (yoyodyne-ifd.429.327) that the exact candidate revision the evidence invariant speaks of is the candidate's tree, the files it carries, not its commit. A candidate of one entry whose tree is identical to the tree of the head the reviewer approved is not reviewed again, and that approval is recorded as its review, naming the run, the approved head and its tree, the candidate commit and its tree, the reviewer session, and that the trees are identical. The harness compares the trees from Git when it builds the candidate and again under the promotion lease immediately before landing; a difference at either earns its own review. The checks still run. A resolved head, a candidate of several entries, and a review that is missing, refused, or recorded without the tree it judged are never covered.

### 7.5 Landing

Before landing, the queue takes the target's promotion lease and reads again the target, holds, directives, dependencies and approval policy. It lands only if the target still equals the recorded base, the checks and review are valid for this candidate, and, where a review was reused, the trees are still identical. It uses compare and swap or an equivalent protected operation and never forces the target. A moved target makes the candidate unable to land: it is built and verified afresh on the target as it stands, and nobody is charged a repair for it. A protected target lands through its authorised pull request and the local branch follows the confirmed result by fast forward, as [merge queue: landing through GitHub](merge-queue-landing-through-github.md) says; an unprotected target keeps local promotion and publication. Neither rewrites an authoritative branch or gets round repository protection.

### 7.6 Checking one entry ahead, and keeping up with GitHub

Where the queue lands on a local branch as the candidate's own commit, it may build the next candidate on top of the current one and check it at the same time, one deep. That candidate lands only if, when its turn comes, the target equals its recorded base; otherwise its results are thrown away and it is built again, with no repair charged. It takes the next candidate in the order and never a held entry. Where landing goes through a pull request nothing is built ahead, because GitHub's merge commit is never the base it was built on, and the queue gives that reason with its result.

While the queue waits on GitHub, its pass runs itself again every minute, apart from the scheduler's watch rounds. Those passes only read GitHub; anything they would change goes through the promotion lease as any pass does; and they stop when the watch session drains or ends, so a stop or a move onto a new build is never held up. Each wait from one landing to the next candidate's first check is recorded.

## 8. Merging with the switch off

With `execution.merge_queue` false, the approved change is replayed onto the current target, and the configured checks, the full race check included, and an independent review run on the replayed revision. Promotion happens under the promotion lease with compare and swap against the target the replay was built on, so a moved target sends the change back to replay. A merge through the forge names the exact reviewed commit, and the forge refuses it if the pull request's head has moved. On GitHub the target's protection should require the configured checks and an up to date branch; `yoyo doctor` reports either missing, naming the setting, and the harness never changes it. A missing setting does not stop integration, because the lease and the pinned merge still hold.

## 9. Failure, withdrawal, recovery and switching off

Only a defect of the change ends its turn and goes back to its run. A conflict, failing work, a refusal by the machinery, the target's own failure, a moved target and unreadable evidence are told apart. A file annotation is evidence, not proof of cause. Work on the target's own failure and existing records of stopped runs are reused rather than duplicated.

Before a queued head is rewritten, handed to repair or moved to another queue mode, its earlier authority to merge is withdrawn and the withdrawal confirmed, using the existing operation that switches off automatic merging and removes it from the forge's queue. Where the withdrawal is unclear, the queue and merge state are read first. A request that already landed goes to completing the landing records, not to a replay. A recoverable stop keeps the same run and its kept work; continuing an integration is reused where its conditions hold; and the existing limits on retries and continuations are kept on record, so neither restarts nor mode changes reset them. A real change to the candidate earns its checks and review again.

An intended change to the target, a publication or the queue is written down before it is asked for, with pinned identities or keys that make a repeat harmless. After a restart, the target, publication and queue are read before any change is repeated. The tracker, run, queue and docket are separate writes, and a partial handover between them is completed explicitly, since no order makes them one; a save with an uncertain result is read back. A missing worker never permits deleting useful kept work.

Switching the setting off stops new admissions; entries already admitted drain in their recorded mode and are not moved or re-armed silently. Moving them to another mode first confirms the withdrawal from the old one, keeps order and history, and earns fresh checks and review on a new candidate.

## 10. What a person sees, and the figures

`yoyo status` and the dashboard show every waiting entry in the order chosen, each with its place, the rule that puts it there, whether a placement put it ahead, its priority and how long it has waited; each held entry with the change it is held for, the shared files and the latest time the hold ends; each returned change waiting to hold with the change it waits for and the files they share; each candidate with every entry and work item in it; for a candidate made by a split, the candidate it came from, why that one was split and the parts still to try; and for each landed entry, the entries landed with it.

From the queue's own records, never estimated: each day, the median and longest wait from admission to landing for priority 0 code, other code and documents, the entries for each landed candidate, the splits, and the failures that did not repeat on any part; each week, candidates started and landed, the time for each candidate, the wait from each landing to the next candidate's first check, the candidates thrown away by checking ahead, the cost of conflicts for each landed code change and the files named most in hand backs. Each attempt's spend, and the files and size of its conflict, can be read from the records as that conflict's and nothing else's.

## 11. Alternatives rejected

Beyond those given with each decision:

- **Keeping the full race check on the queue's list on this machine.** It was more than half of each code candidate's time and the commonest failure not caused by the change.
- **Checking more than one candidate ahead,** which multiplies the work thrown away when one fails, **or checking ahead on the GitHub path,** where every such candidate is thrown away.
- **Starting the review beside the quick checks on the GitHub path.** Little time is saved, and a candidate failing a quick check would already have spent on a review.
- **Keeping a returned change's place by age, or putting it behind priority 0 code.** It would go behind others and conflict again, which is the repeated work the operator directed against.
- **Stopping all landings while a change is brought up to date, or a hold with no limit.** A session and its checks can take an hour or more, and one stuck session would block a shared file for good.
- **Holding only the conflicting files, or files only the resolution changes.** The next conflict can be in any file the change touches; a file only the resolution touches could take another change's hold for an unlikely conflict.
- **Comparing returned changes two at a time.** Three can then each stand behind another, and none ever holds.
- **Reviewing only the resolution, or recording the resolved head as approved.** What lands is the whole candidate on a target the change has not met, and no reviewer judged the resolved head.
- **Resolving conflicts by a tool.** Keeping both sides by rule can build and still be wrong; the recorded files and size of each conflict let this be weighed on evidence later.
- **Refusing to start items that touch the same files at once.** The files are only a forecast, and holding such items would leave developer slots idle with ready work waiting.
- **Letting changes to the same file share a code candidate, mixing priority 0 code with other code, or using a batch's review for its parts.** Changes to the same file break together and are the hardest to tell apart; lower priority code would delay urgent code by a whole split; a part is a different commit.
- **A separate record for a batch beside a record for each entry.** Two records would have to be kept in step through every crash.

## 12. What is built and what is not

Compared with the code at main 3be6ea04 by searching for each piece, not by a full reading:

- **Built:** the switch and admission; the 16 MiB limit on the queue's record; the order with the age rule removed, placement, the 24 hour report and remembered priorities; the next turn and the hold for returned changes, and the fresh sessions; admitting a confined resolution; the cheaper model setting and its trial; document candidates of up to eight and code candidates under `execution.merge_queue_code_batch`, with the split; a candidate's list of entries, the shared landing and the shared cost; the declared check list with the race check added at admission; checks and review side by side; checking one ahead on a local branch; the pass every minute while waiting on GitHub; reusing a review for an identical tree.
- **Not found:** the history files for ended entries and the report at 4 MiB. The weekly queue figures in section 10 were not found beside the weekly check figures when last looked for on November 21, and were not looked for again for this design.

The pieces left are independent of each other. Turning them into work items is the development manager's, and their order is the Lead Product Manager's.

## 13. What a reviewer can check

- An admission repeated for the same run and head is one entry; a record past 1 MiB and under 16 MiB is admitted and read back; one that would pass 16 MiB is refused with size and limit named and the record unchanged.
- With the record past 1 MiB, an admission moves only ended entries, unchanged, leaving waiting entries and the next order alone; a crash between saving the history and the record loses no entry and admits nothing twice; an unreadable history file refuses only the admissions that must read it, naming it.
- A priority 0 code entry admitted after waiting documents is chosen first; an older lower priority entry goes after a newer higher one; a priority or placement changed after admission changes the next choice; a placement never lifts an entry into a higher rule.
- A document entry admitted after waiting ordinary code is not chosen while that code waits; one admitted before it goes ahead of code admitted after it; after a document candidate lands, ordinary code goes next where any waits.
- Whether an entry is a document is decided by its paths alone, with the tracker readable or not, and the same test chooses its checks.
- One report is filed for the Lead Product Manager once an entry has waited 24 hours, and none again while it waits.
- With the tracker unreadable, remembered values order the entries, an entry with none goes last among code, and the record says so.
- A change brought up to date after a conflict is chosen next, alone, ahead of priority 0 code; of two, the one handed back earlier goes first; it still waits for a candidate being checked and for an entry its item depends on; a document whose publication conflicted never gets that turn.
- Two returned changes sharing a file never hold at once; a hold stops every other entry touching a held file and none that touches none, never stops the four kinds listed in section 4.2, and ends as section 4.2 says, at the latest after two hours of holding counted across restarts.
- A returned change that merges cleanly when its attempt would start rejoins with no session and no attempt used; each attempt is a new session, and no author of the change or its resolutions reviews its candidate.
- A confined resolution rejoins without a review and its candidate is reviewed whole, given the conflicts; one not confined is reviewed before rejoining; no surface shows a resolved head as approved before its candidate is.
- With `conflict_resolution_model` unset, models are chosen exactly as without it; with it set, only an eligible first attempt uses it, and a run on the stronger model stays there.
- Document candidates hold at most eight entries within the review size limit, none sharing a file; a failed one is tried entry by entry and only an entry failing alone is handed back.
- With `merge_queue_code_batch` at 1 every candidate holds one code entry; above 1 code entries touching different files share a candidate in order, and the entries section 5.2 passes over wait with the reason recorded.
- A code candidate's review refusing named entries hands back only those; a failed check halves it, a passing part lands, only an entry failing alone is handed back with a repair charged; a failure that repeats on no part lands everything and is recorded; a restart between parts goes on from the next part.
- A candidate of three entries records them in order with the first in the single field; its landing is recorded on the candidate, all three runs and all three items, and completed after a restart without landing again; its cost is three equal shares adding up to the whole.
- A candidate lands only with every owed check passed on exactly its commit and its review approving that commit; a failing check stops the review and the review's spend is recorded; a change with Go code and no passing race result on its head gets the narrowed race check unless a required GitHub check is the race check.
- A check ended by the machine is run once more, and a second ending withdraws the entry naming the check, with no repair spent; after a restart passed checks are kept only where commit and check set digest are both recorded.
- A one entry candidate with a tree identical to the approved head's lands with that approval recorded as its review; any difference, at building or just before landing, sends it to review; the checks still run.
- A moved target rebuilds the candidate at no charge; a candidate checked ahead lands only on the base it was built on; nothing is built ahead where landing goes through a pull request.
- While waiting on GitHub the queue passes every minute, changes nothing outside the promotion lease, and stops when the watch session drains or ends.
- With the switch off, only the replayed, checked and reviewed revision lands, a moved target sends it back to replay, and `yoyo doctor` reports missing branch protection without changing it.
- Status, the dashboard and the figures show what section 10 lists, read from the queue's records.

## 14. What this rests on

Read whole at main 3be6ea04 for this merge: the four merged designs, the merge queue part, and the document landing route. At the same commit, `changeIsDocument` and `documentRouteDirectories` in `internal/orchestrator/documentpublication.go` were read, and `internal/orchestrator/mergequeueorder.go` was searched to confirm it decides document entries with the same test. What section 12 says is built rests on searches for each piece at that commit and on what the merged designs recorded, not on a full reading of the queue's code; the history files were looked for in `internal/runstate/mergequeue.go` and not found. The November figures are those the merged designs recorded from the work items and the operator's assistant; the queue's records were not read for this merge.