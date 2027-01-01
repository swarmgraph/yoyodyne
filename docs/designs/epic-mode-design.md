---
id: epic-mode-design
kind: design
title: 'Epic mode: naming epics, the one decision on what starts, what joins, checking the whole epic, cost and when roles run'
supports:
    - v1-goals
    - operations-goals
covers:
    - internal/epicscope
    - internal/maystart
    - internal/epicprogress
    - internal/epicjoin
    - internal/epiccheck
    - internal/epicwake
    - internal/epiccost
checked_at: e56068fceff74ece0152c02788405f7651152ea9
built: partly built
parent: epic-mode
status: active
revision: 16
changed:
    action: amended
    by: architect
    at: 2027-01-01T05:26:46.60246Z
    reason: 'yoyodyne-xbxo8: the design said an epic member is done in one of three ways. The code on main has a fourth: work a role finished in its own conversation that changes no file, closed by the Lead Product Manager with changes_no_file. An earlier revision of section 4 alone was refused in review because the rest of the design still contradicted it. This revision states the fourth way in section 4 and corrects the opening, the built list, the progress record, the Delivered state, what the check of the whole epic is given, the Lead Product Manager''s events, the rejected choices and the reviewer''s list to agree. To stay inside the size limit it cuts dated history, some file citations and repeated reasons, mainly in the subsection on reading a configured query; no other rule changes. Read on main at e56068fce in internal/chat/epicnofile.go, internal/epicprogress/nofile.go and internal/readmodel/epicnofile.go. No test was run.'
approved:
    policy: approvals.designs
    revision: 16
    by: harness
    at: 2027-01-01T05:26:46.60246Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 484, for document-484.1 under the automatic approval policy
---
# Epic mode

Part of: overview > epic-mode

The operator can name the epics the factory works on and turn epic mode on. While it is on, the factory starts only work inside the epics he named and has not ended, and every other start is refused with a reason a person can read. A project that names no epic behaves exactly as it did before epic mode existed.

It serves the autonomy goal: the operator's one act of naming an epic is enough to see it through, and he is asked only about work he did not already name. It serves the goal that spend follows the work, because each epic's cost is counted and can be limited, and roles run for an epic's events rather than by the clock. It serves the traceable chain, because a member counts as done only on records the harness wrote: a change on the target branch, an approved run that needed no change, or a role's finished work that changes no file.

This design merges seven earlier ones, now in the history folder, where each dated ruling and its full list of rejected choices can still be read. This document states the decisions that still apply and what is built. How the code does it now is in [the epic mode part](../parts/epic-mode.md) and [checking a whole epic](../parts/checking-a-whole-epic.md).

The pieces keep their numbers: 1 to 6 for naming, the one decision and status, 7 to 14 for the rest. Each section below names its pieces, so a code comment that cites a piece still finds it here.

The documents below this one:

- [How many pieces may join an epic](../decisions/how-many-pieces-may-join-an-epic.md): the limit on pieces joining without the operator, and what happens to a piece turned away for it.
- [The scheduler reuses one status picture for epic events until something it reads changes](../decisions/reading-epic-events-between-changes.md): how the scheduler works out the events of section 9 at each pull without rebuilding the whole status picture every time.
- [The standing epic, and epics the Lead Product Manager chooses](standing-and-chosen-epics.md): keeping two or three epics open at once. Not built.

## What is built and what is not

Checked against main at cdef496c on December 15, 2026. Parts that changed were read again later, most recently when a member is done, at e56068fce on December 31, 2026.

Built: pieces 1 to 14; taking an item out and keeping one out; all four ways a member is done (section 4), including members carried in a role's conversation, members whose only work is a check, the tie to the item that delivered a member's work, and work that changes no file; the check of the whole epic running the configured checks and an environment's test on the commit it reads, and keeping each failing test's output; the wake for a landed design that names build pieces; the report that moves an epic's step to the operator (step 3 under section 9, when each role runs); reading a query the operator configured while epic mode is on (rule 10 under section 2), with an intake question waiting on the Lead Product Manager starting her pass; a build piece a member's design names joining without the operator (the fifth act under piece 9); a limit on joining pieces that grows with the members the operator put in (point 4 of section 5).

Not built:

1. **Documents landed with no run, kept in each conversation's record** (under when a member is done). Status still reads every conversation's event log to find such a landing.
2. **Managing work as epics** (section 10), which is in a design of its own.
3. **The role that makes a piece decides whether it joins an epic, and no reviewer does.** [Who decides what joins an epic](../decisions/roles-decide-what-joins-an-epic.md) holds the decision, its build pieces and what happens to pieces already judged. Until they land, section 5 says what the code does.

The first is a build piece at the end of this design.

## 1. The record of named epics: pieces 1 and 8

One file for the product, `epic-scope.json`, beside the file that records the hold on new work, owned by `internal/epicscope`. It is written under a lock, whole, to a temporary file that replaces the old one. No file means epic mode is off. A file that is there and cannot be read whole is an error, never read as no file, and nothing the decision is asked about starts on it. Reads are strict, and a record without its mode written out is refused rather than read as off.

It holds whether epic mode is on, and one entry for each naming of an epic: the epic's item; when, from where and with what words the operator named it; the members, each with when and by which act it was put in, and its title, description and acceptance criteria copied; a copy of the epic's description as it read when named; the items taken out, with his words; any budget; and when it ended and his words. At most one entry for an epic is open. An entry that has ended is never changed or removed.

Only a command the operator runs writes it. Each command is refused to a process the harness launched for a role or started itself, no block a role can write reaches the record, and the scheduler has no call that writes it. A test holds the folder to the list of files that do.

**One other way in is decided and not built: the operator's own act on the dashboard.** On December 29, 2026 the operator asked to answer their own decisions where they meet them (yoyodyne-x3ma4). Once it is built (yoyodyne-8a8zs.17), the operator may add an item to an open epic, keep one out, and set an epic's budget from the page. Until then the paragraph above is the whole rule. These limits hold for it:

- It is taken only for a request that carries a person's own dashboard token, where that person holds the grant to own intent. The shared token and every role are refused.
- What the commands refuse does not change, and a dashboard the supervisor started could not run them. The page calls the function that the command calls after its own refusal, and the token shows that a person is acting.
- Every other refusal of these commands, such as an item that open work outside the epic could block, holds on the page in the same words.
- This record gains no field. Who took the act, and where, is kept in [a file beside it](answering-a-decision-on-its-item.md#what-is-recorded). The test that holds the folder to its list of writers gains the one file that carries these acts.
- Naming an epic, ending one, and turning epic mode on or off stay at the command line.

**Membership is the recorded list of members and the pieces recorded as joined, and nothing else.** It is never worked out from the tracker: an item's type, a parent link made or moved later, a shared prerequisite and an item a role attaches all leave the scope as it was. The epic itself is not a member and is not run as work of its own. An item belongs to at most one epic the operator has not ended; a delivered epic keeps its items until he ends it.

### The operator's commands

- `yoyo epic start <item>` turns epic mode on where it is off and names the epic, printing every open item below it and recording exactly that list as its members. It refuses an epic whose description is empty, an item another open epic holds or that joined one (naming that epic), and an epic while any item outside it could block a member (under piece 9). It is refused while any path on the closed list is not wired.
- On an epic that has ended, `start` writes a new entry: a new time, a new copy of the description and of each member's text, and nothing carried over. On an epic still open while epic mode is off, it turns epic mode back on, writes no entry and changes no members, and prints the members and any open item below the epic that is not one, with the add command for each. On an epic still open while epic mode is on, it is refused with the add command. Whenever it turns epic mode on it prints every other open epic now worked on again, with the command that ends each.
- `yoyo epic add <epic> <item>` puts an item in. It is refused for an epic with no open entry (giving the start command) and while the item reaches an open item outside the epic; the refusal names each such item and gives one add command listing them all, which brings them in as one act of his. An item he adds is never counted as a piece that joined, and never compared after an edit. As a member it can raise the limit on joining pieces (point 4 of section 5).
- `yoyo epic remove <epic> <item> --words <text>` takes an item out (below).
- `yoyo epic end <epic>` ends it and keeps the record. It is refused for an epic with no open entry. `add` and `end` both work while epic mode is off, so he can settle what is open before turning it back on.
- `yoyo epic budget <epic> <amount>` sets the limit under piece 12.
- `yoyo epic list` shows the record. `yoyo epic off` returns the factory to goal mode, ends no epic, and prints the epics still open and the command that ends each. Epic mode stays on when the last epic ends; turning it off is a separate act, so ending one epic starts nothing unrelated.

His acts on a document that serves none of the open epics are in [documents in epic mode](documents-in-epic-mode.md).

### Taking one item out

`yoyo epic remove` writes, in the epic's entry, a list of removed items: the item, when, his words (required and bounded, because the check of the whole epic is given them), and where it was a member, when and by which act it was put in. A member leaves the list of members in the same write. The command writes the removed list and never the progress file. A joined piece is in the epic unless it is on the removed list; one that is there cannot join again and still counts as a piece that joined. `yoyo epic add` puts a removed item back, and the earlier removal stays as history.

It refuses an epic never named or already ended, empty words, and an item not in the epic, with one exception: an item the harness asked him about under pieces 9 or 11 and that never joined. That removal is recorded as kept out, with his words and the time and no time of being put in. It is his no, it takes the question off every list, and it makes no earlier check of the whole epic out of date. Where the epic's progress cannot be read, a member in his record can still be taken out and any other item is refused with that reason.

A removed item may be taken by another epic. A run under way for it waits with its work kept the next time it asks the decision. What it cost stays counted. Pieces that came from it stay, and the command prints each with the command that takes it out. A check of the whole epic that had not passed is made again, and that one is not a round of correction. A delivered epic stays delivered. A record without removals is written byte for byte as before, and a build older than this refuses one that has them, which is the safe side.

## 2. The one decision: pieces 2 to 6

`internal/maystart` holds the only code that answers whether something may start. It is given what is about to start and by which path, and answers may, may not with the reason and what would let it go ahead, or could not tell. Only may starts anything. It is asked beside the hold on new work, the hold for design and every other check, and a yes lifts none of them, so naming an epic never passes over an item's design.

The operator's own conversation with a role, and a question one role asks another inside a turn already allowed, always may start, and are answered before the record is read. Then, in order:

1. The record, or while epic mode is on the progress files, cannot be read: could not tell.
2. Epic mode is off: may.
3. What is about to start is not said, is on no path in the closed list, or is not what that path starts: could not tell.
4. A paid session that judges an epic and belongs to no run (a joining judgment, the check of the whole epic, the judgment of a review comment): may only for a naming not ended whose progress can be read; may not where it ended; could not tell where its progress cannot be read. Nothing is kept of such a refusal, and no call is made.
5. A developer run, repair, continuation or any other run for a work item: only where the item is in an epic not ended. The refusal names the open epics he could add it to. An item in two open epics, which only a file changed by a person can make, starts nothing, and status names both. An epic whose progress cannot be read lets nothing in it start, and other open epics carry on.
6. A run that publishes a document: only where the items it answers include an open epic or a member of one, or it covers code a member touches. Three are let through whatever they answer: a write a person's own command asked for; one write the operator's answer let land, for that write alone; and a revision that only adds links from a document down to its children, each asked for by an open follow-up its owner owns (decision 4 of [the design on missing child links](missing-child-links-reach-their-owner.md)).
7. A pass of the Lead Product Manager, the development manager or the architect: only for an event of an open epic that the role owes a step for, under piece 13.
8. A program manager's pass, the architect's pass over items labelled needs-design, and the review of unmet goals: never.
9. Bringing the target branch up to date with the team's branch: while some named epic is open, because a member's change lands on that branch.
10. Reading outside messages for a query in the project's intake configuration: may; see below.
11. The check of a document against the code it covers: may, inside the open epics or outside them. The turn that rewrites a document a check found untrue: only where the document is inside an open epic, as rule 6 judges it. Nothing is kept of a refusal, and the document stays listed with what its check found. [Documents in epic mode](documents-in-epic-mode.md) holds the operator's ruling behind this.

In every path a decision that could not be made is a refusal.

### Reading a query the operator configured

Ruled December 21, 2026 (yoyodyne-ifd.435.111). Until then rule 8 refused all reading of outside messages while epic mode was on, so the intake epic's own trial, the first real query end to end, could never be done while that epic was open.

**What is read.** Every query in the intake section of the project's configuration is read on its own schedule while epic mode is on, exactly as it is with epic mode off, whether or not any epic is open. Only the operator can write that section, because a role's write refuses all of it (section 7 of [scheduled message intake](scheduled-message-intake.md)), so a query being there is his own act authorizing that reading and its spend. The intake hold, the intake brake, the daily limits and the limit on questions apply as they always do. A record of named epics or progress files that cannot be read is still could not tell under rule 1, and refuses the reading with the reason.

**What a decision to start admits.** Admission is not a start: the item is admitted under section 5 of the intake design as it would be with epic mode off. It is in no epic, so rule 5 refuses every run of it, the refusal names the open epics he could add it to, and the Blocked list shows it among the work outside every open epic. It starts once he adds it with `yoyo epic add` or epic mode ends. Nothing joins it to an epic by judgment: the harness admits it, and no role's create action names an epic for it.

**A question to the Lead Product Manager.** The harness files an intake question as a report addressed to her (section 7 of the intake design). While any epic is open, such a report waiting on her starts her pass, as a critical report waiting on her does under section 9. It is gathered with other events for ten minutes, and it is bounded by `questions_per_day`. Without this rule the question could end as ignored after seven days with nobody having seen it. A question reserved for the operator with `questions: person` reaches him as it always does, and starts no role pass.

**What it costs.** The reader sessions and the tests the Lead Product Manager asks for are spent under intake's own kind of spend, and are charged to no epic. An item admitted from a message and later added to an epic has its own runs charged to that epic, as any member's are. An epic's limit never refuses the reading.

**Rejected.**

- *Reading only while an open epic has the query's trial as a member.* No record ties a query to a work item, finding the trial from an item's words is the membership this design rejects, and a new configuration key would ask the operator for setup at every trial.
- *Keeping rule 8 as it was.* The operator's own configured query would be refused by a rule meant to keep work he did not name from starting. Reading a message starts no such work, because what it admits still waits under rule 5.
- *Letting what a message admits start, or join the epic that holds the trial.* Work he never named would start, which is the one thing epic mode exists to prevent.

**Where it is built.** Rule 10 is the message reading case of `decide` in `internal/maystart/maystart.go`, and the wake is `intakeQuestion` in `internal/readmodel/epicwake.go`.

### Every path that starts work

The closed list is `Paths` in `internal/maystart/paths.go`, and every path on it asks first. Code that starts work in a way not listed adds its path to the list, and the architect rules on which rule judges it; `yoyo epic start` is refused while any path is not wired.

| Path | Rule |
| --- | --- |
| the scheduler pulling ready work; a run the operator names; the test run that checks whether a hold can lift | 5 |
| a fresh run or a repair the development manager decides after a stop; a ready item the development manager decides to start directly; finishing an interrupted merge; continuing a silent run or one whose checks ran out of time; picking up a waiting or interrupted run; a repair from pull request feedback | 5 |
| the attempt to bring a handed back change up to date; the run that resolves a conflict with the team's branch; the run that brings in a pinned outside file | 5 |
| bringing a change queued to merge on GitHub, or one waiting for a person to merge it, up to date; taking up the checks of a run stopped because GitHub refused the harness's login | 5 |
| publishing a document | 6 |
| a role's recurring pass; a pass started by an event, a label, a request, a delivery of critical reports, the summons after an automatic hold, delivering a stopped run to the development manager, or the turn that corrects a refused tracker block | 7 and 8 |
| the review of unmet goals | 8 |
| reading outside messages for work | 10 |
| bringing the target branch up to date with the team's branch | 9 |
| the check of a document against the code it covers; the daily document pass's turn that rewrites a document a check found untrue | 11 |
| the joining judgment; the check of the whole epic; the judgment of a review comment | 4 |
| a review of a branch a person asks for with `yoyo review` | always starts, asks nothing, keeps nothing; nothing the harness starts by itself may use it |

Where each asks:

- **Conflict and outside file runs** ask beside their call to the hold on new work, before a run is reserved or anything fetched; the outside file run asks about the item its record is for, never the bookkeeping item. A refusal spends no attempt and clears by itself. A refused outside file record is passed over so it never keeps a later one from starting.
- **The three that put an ended run back to work** (a queued merge brought up to date, a person's merge brought up to date, a login stop's checks taken up) ask before their check of the hold on new work. A refusal leaves the run, the item and the pull request as they are, is never handed on as stuck, and for the login stop does not end the look at the other runs.
- **A role pass** is found due by a read that changes nothing, then the decision is asked, then the pass is claimed, in the one loop of `Trigger.Start`. A refusal takes no place among the passes running, moves no schedule, cursor, request, label record or report, and is not a missed pass. A pass already claimed takes all its turns.
- **The summons after an automatic hold.** The hold is placed whatever the answer. A refused summons is kept in the watching session and made again at each pull while the hold stands. It is lost at a restart, which is accepted: the hold stays on status.
- **Delivering a stopped run** asks once inside `Escalator.deliver`, before anything is claimed or recorded. A refused delivery stays outstanding, spends no attempt, and holds back no step of the run that needs no judgment.
- **The team branch update** asks once an update is found due and before any work. Following a pull request already open, landing a merge already checked and approved whose commit is still held, and saying why a conflict still waits begin no work and do not ask.
- **Publishing a document** asks for a new run only. A document run already started carries on to its end.
- **Reading outside messages** asks once before any due query's reader runs. A refusal reads no message and moves no query's time.

### What is already under way when epic mode turns on

A session running finishes the step it is in. A run of an item outside the epics then waits before its next provider call, gives back its developer slot, and keeps its claim, branch and checkout until the item is in or epic mode is off. A conflict run already started waits the same way. An outside file run already started carries on, because it holds no slot and one left waiting would keep every other record from starting. A change already in the merge queue carries on to landing; if handed back, the repair asks first. A document that may not start stays confirmed and waiting with nothing counted against it.

### What is kept of a refused start

One record, `not-started.json`, with one writer, `internal/maystart/refusals.go`. A failed write is reported and never permits a start. A refused start is not a report, spends no attempt and is not shown as a failure.

- **A run of a work item:** one entry per item and path, with the last reason and when it was first and last refused (the last may lag up to ten minutes). Cleared when a run of it starts, when it closes, or when the operator's act lets it start.
- **A queued or person's merge update:** the entry also names the run. A check that finds an update due and is refused makes or renews it; one that finds none due, cannot tell, or finds the run cannot be put back takes it away; a process that cannot look, or a person's merge check in a process hosting no runs, leaves it.
- **The team branch update:** one entry per target branch, cleared when the update begins or none is due. Turning epic mode off does not clear it.
- **A document:** one entry by document, with the write, the items it answers, the reason and the times. Cleared when its run starts, when the decision would allow it, when it is withdrawn or handed back, or when epic mode is off; not when an item it answers closes.
- **A role pass:** one entry per role, agent and path, counted once each time the pass comes due (a schedule's due time, the oldest outstanding event, request or report, or a label's item and change), not once a pull, and the same across a restart. Cleared when a pass of that role is allowed or epic mode is off.
- **The review of unmet goals and reading outside messages** keep nothing; status asks the decision.

The list of unpublished pull requests leaves off a queued or person's merge change only while all hold: `not-started.json` can be read, has an entry for the item under the fitting path, naming this run, last refused within the hour, and the decision (asked with `Decide`, which keeps nothing) refuses the update now. Otherwise it is listed as before. Epic mode may hide only a wait it causes.

## 3. The progress record: piece 7

The harness keeps its own memory of each naming in `epic-progress.json`, beside the operator's record, written by `internal/epicprogress` under a lock and whole. The operator's commands never write it, and no block a role can write reaches it, except that a close action the harness has checked adds one of the two records kept beside the entries.

One entry per naming, found by the epic and the time it was named. A naming made again starts empty; the old entry is kept. Each holds the pieces that joined, with what each came from, the judgment and its session, and the digest of each text judged inside; review comments acted on, by the forge's identifier; each check of the whole epic, its commit and what it found; corrections owed; delivery; members' texts copied late; reports and questions filed for the epic, each identifier written before the filing; and each start and paid call reserved for the epic, with its result once known. Where a run's record already holds a reservation, the entry points to it.

Beside the entries, not inside any one, it keeps the ties of members to the items that delivered them, and each member closed as work that changes no file (both under section 4), so ending and naming an epic again keeps them.

**What shows an entry once existed.** A third small file lists the namings whose entry has begun. Before the harness first acts on a naming it writes the empty entry, then lists it, then acts. A naming in neither has not begun. An empty entry not listed is what a stop between the writes leaves, and it is listed. A naming listed with no entry, or an entry with content that is not listed, is unreadable: that epic lets nothing start, others carry on, and ending and naming it again mends it. Either file there and unreadable means the decision could not tell. Both files missing read as not begun: joined pieces fall out, the count of joined pieces and the rounds start again, and a paid call may be repeated. That is accepted, because only a person removing both can cause it, and status says progress is missing where an epic's runs are older than any entry.

**Every paid call is reserved before it is made**, its identifier written first. A reservation with no answer is looked up before anything is sent again. A result that cannot be known is written beside the reservation, and step 2 of section 9 says what follows.

An operator's act and a join take the operator's record lock and then the progress lock, always in that order, so no act comes between a join's check and its write; the record's package offers a reading under its lock that cannot write it.

## 4. Where an epic stands: piece 8

The read model works out one state each time; the first that fits applies.

1. **Cancelled:** the operator ended it before it was delivered.
2. **Delivered, integrated:** every member is done, every change the members needed is on the target branch, and the check of the whole epic passed.
3. **Delivered, handed over:** the same where a person merges, with at least one approved pull request still open. A pull request a person closes unmerged opens the epic again and goes to the Lead Product Manager, as [the publishing guide](../guides/configuration/publishing.md) says.
4. **Working:** a member is running or ready, the check is owed, or a role owes a step. A member ready only because the budget refuses it does not count as ready.
5. **Out of budget:** nothing under way, and the next start is refused by the budget.
6. **Waiting on the operator:** everything left waits on a step only he can take, for a reason on the closed list.
7. **Blocked outside the factory:** everything left waits, and at least one wait is on something other than him. Status names every wait, his included.

While Working, status names each step owed and its role. A check whose answers include both a step reserved for a person and a plain cannot be told owes both. An ended epic's state is worked out from what stood when it was ended. An epic opens again when he adds a member after delivery or a person closes a pull request unmerged; the old delivered entry is kept as history. A suggestion found during an epic starts nothing and is counted on status beside work held out.

### When a member is done

A member is done in one of four ways, read each time from the records and never from a document's text or a close reason. Only the two delivered states and cancelled finish an epic.

1. **Its change is on the target branch.** A commit the harness recorded for that member (its run's approved head, or the merge commit recorded on confirming its pull request merged) is in the target branch at the commit the read model reads. The forge saying it merged is not enough, and the read model asks the forge nothing. A merge not yet confirmed is shown as waiting for that confirmation.
   - **A design or ruling member** has a document as its change. The run that published the write records the items the write answers (those its owner named, and the item its reason names by its first word) and its landing commit. A document landed with no run is tied through the owning conversation's record of the landing.
   - **Only a first landing counts, for a member no conversation carries.** A revision, copy or retire finishes no such member, because a role may name an open member on a revision only so that epic mode lets it be published. For a run in this repository, Git is asked for the oldest commit that is not a merge and first added the file in the history of the commit the run landed. It must be the run's own, and not in the history of where the run started, its review base, or the target as the run found it on landing. In a companion intent repository, and for a landing with no run, the harness's record that the write created the document decides. A reading that cannot ask Git finishes nothing, and a Git question that fails makes the reading fail.
   - **A member carried in a role's conversation**, whose executor names that role's conversation, is finished by any landed write of that role answering it: a creation, revision, placement or retire. The bare `conversation` executor accepts any management role. The executor is set by the Lead Product Manager at admission, which keeps this apart from the error the first landing rule stops.
   - **A member whose work landed under another item** is finished by a tie. The role closing it gives the close action's `delivered_by`, naming one item. The harness first checks that item exists, is not the member, is closed, is done by its own landed change on the target branch now (not by a tie, its children or a run with no change, so ties never chain), and that the member is in an epic not ended; otherwise it refuses and changes nothing. It writes the tie, then closes the member; on an item already closed it writes the tie and closes nothing. A second tie replaces the first and keeps it as history. Status checks the tied item's change again at every reading, and names a tie that no longer counts. The check of the whole epic is given each tie as that member's change, because whether the other item did this work is the closing role's judgment.
   - A document naming only the epic, or listing the member as code it covers, does not count. A member whose ruling can only be a revision, and which no conversation carries, is finished by a new decision record answering it.
2. **Its run was approved with no change.** The run ended complete, the reviewer approved it as that item's work, and it recorded no change and no pull request. A member whose whole work is a check a developer run makes is done this way: the reviewer is shown every environment test result recorded on the commit under review, which for an empty change is where the run started. A run the reviewer escalated does not count.
3. **It is closed and every child it holds is done**, at any depth, by these same ways. The children are not members, start nothing and do not count toward the number that may join. The check of the whole epic is given their changes as the member's.
4. **It was closed as work that changes no file**, such as a note a role wrote in its own conversation. Three things are recorded: a named role's conversation carries the item; that role recorded it finished before it was closed, and it was not sent back since; and the Lead Product Manager closed it with `changes_no_file`. The harness checks the first two before it closes anything. The record is kept beside the ties and belongs to that one closing, so an item opened again and closed without it is not counted. Given on an item already closed as done, it makes the record and does not reopen the item. It is refused for an item a developer run carries, a retired item, and an item in no epic the operator has not ended. The check of the whole epic is given the member, that it changed no file and what both roles said, and judges whether the work was done.

A member closed with none of these is named as closed without a landed change, with any document on its way beside it, and is the Lead Product Manager's step. A cancelled or given up member, and one whose pull request a person closed, is hers to decide: admit it again, or have the development manager write a piece in its place, which joins as a split. Only the operator can take one out so the epic delivers without it, and he is asked with the command.

## 5. What may join an epic: piece 9

A new piece joins an open epic without the operator only when all of these hold:

1. It was made by one of five acts: the development manager splitting or replacing a member; a correction from the check of the whole epic; a correction asked for in review of a member's change; the Lead Product Manager admitting a finding naming the epic; the Lead Product Manager admitting a build piece a member's landed design names.
2. Its record names what it came from.
3. A reviewer session that wrote none of it, and made none of what it came from, was given the copied description, the removed items with his words, the piece's title, description and acceptance criteria, and the text of what it came from, and answered that the piece asks only for what those already ask, and nothing he took out.
4. There is room: fewer pieces have joined that naming than may. The most that may is twelve, or twice the number of members he has put in, whichever is larger, worked out from his record at each reading. A piece that joined is not a member he put in, so joining never raises it, and no setting does. A removed piece still counts as joined; his adds never do. [How many pieces may join an epic](../decisions/how-many-pieces-may-join-an-epic.md) holds the decision and its reasons.

An item that already exists never joins by a role's act or a judgment. Answered outside or cannot tell, or with no room, a piece does not join, starts nothing, and is a question about scope (piece 11), except a finding or a build piece, which put one question to the operator as the finding's subsection below says. Each judgment is reserved before it is made.

**A piece turned away for the limit alone** is judged once there is room, such as after he adds a member, oldest first, under a new reservation. Judged inside, it joins, and a question already filed about it is recorded as answered by that. Judged otherwise, the question that still stands keeps standing with the new reason, or one is filed where none stands. One he kept out, or made from something no longer in the epic, is not judged. Status says how many have joined and how many may.

### A piece split from a member

The session is also given the member's text as copied into his record when he put it in. A member put in before copying existed is copied once, at its first judgment, into the progress entry and marked copied late. A piece of a joined piece is judged against that piece's text as last judged inside. A later edit of a member never widens what its pieces may ask. A member he took out gives nothing. Members named at the start and added later are treated alike.

### An item outside the epic that could block a member

From every member, joined piece and the epic's own item, follow two kinds of tracker link, a dependency waited on and a child held, at any depth, stopping at a closed item or one in the epic. Every open item reached outside the epic could block a member.

- `yoyo epic start` and `yoyo epic add` are refused while one exists, naming each with the member and the link and one command adding them all.
- While epic mode is on, every path by which the harness writes a link for a role refuses one that would make an item in the epic wait on, or hold, an open item outside it, naming the member, item and link and the add command. A decided proposal carrying such a link is refused whole, whoever decided it. A new piece made by one of the five acts is created with its link and joins or not in that act.
- A link that stands anyway (from before the rule, written by a person, or an item opened again) is found on every scheduler pass and filed once as a question to the Lead Product Manager with the add command, its identifier written into the progress entry first, and shown on status. No question is filed about a piece while the judgment that may let it join is owed or not yet answered. The question waits on her first, so it is said in its item's thread and never sent to the operator directly. It never joins on its own.
- The harness never removes a link and never refuses the operator's own commands. Where the links cannot be read, the start, add, link or proposal is refused and the pass files nothing.
- **Items the harness files for a failing target branch**, recorded as such when filed, start while epic mode is on, outside every epic and ahead of members, join nothing, file no question, and the member's link to them is allowed. An item a role files or links is judged by the rules above whatever it says.

### A piece edited after it joined

A joined piece starts a developer only on text judged inside. The code that starts each developer session compares the digest of the title, description and acceptance criteria it hands over with every digest judged inside. A new text is judged; inside, it goes on; outside or cannot tell, it waits as a question about scope, and no edit is judged again until the handling of that question is recorded. A text already judged inside makes no call. However often it is judged, a joined piece counts once toward the limit. An item he added is never compared. Where the item cannot be read, no session starts.

### A finding admitted while epic mode is on

The Lead Product Manager's create action, admitting a report or a role's finding, may name one open epic in an optional field, refused with epic mode off or the epic not open. The finding is judged against that epic alone, by a session that is neither the finder's nor hers, given the description, each member's copied text, the removed items, the finding and what it came from. Judged inside, and with room under the limit, it joins under the two locks with its digest kept, with no parent link to the epic's item. Otherwise, or where it reaches an open item outside the epic, the harness puts one question to the operator under "Needs your decision", offering the add command built from the identifiers (with any blocking items) and the remove command that keeps it out, its identifier written first. Nothing waits on his answer, so the question is said in the finding's own thread and on the list the Lead Product Manager is handed, where his assistant reads it, and is never sent to him directly. A finding that did not join is not judged again, unless it was turned away for the limit alone and there is room. An admission naming no epic is a suggestion and makes no call.

**When a question is answered.** Once a question this section files is answered, its item's thread says so: the answer, any words given with it, who gave it and when. An add command, a remove command or the command that keeps an item out is recorded as the operator's whether he typed it or his assistant did for him, and the note says that rather than guessing which; the Lead Product Manager's handling of a question about an outside item is said as hers. This is `internal/slack/epicanswers.go`. Only a step that waits on his answer, such as a piece her answer named him for, which starts nothing until he answers, is sent to him directly, and status lists it as waiting on him.

### A build piece a member's design names

Built. The create action carries an optional field, `epic_build_piece`, naming the open epic, the member, the document and the build piece as the document writes it (`internal/chat/epicbuildpiece.go`). It is refused with epic mode off, a closed epic, a member not in the epic or taken out, a document not on the target branch, beside the finding or check field, and for a build piece already admitted, read from the progress entry where the new one is written before its judgment is reserved. The progress entry records the piece with the commit of the target branch its document was read at (`internal/epicprogress/buildpiece.go`). The session, which is neither hers nor the document's writer's, is given what a finding's is, with the document at that commit (`internal/epicjoin/buildpiece.go`). Inside only where the item asks for what the build piece asks and no more, and that is already asked by the description or the member's text, because a role writes the design and it never widens the epic. Joining and the operator's question are as for a finding, so that question too is said in the item's thread and never sent to him directly. It may wait on another piece of the same design that joined first; she admits a design's pieces in its order.

## 6. The check of the whole epic: piece 10

When every member is done, one reviewer session that did none of the epic's work is given the copied description, the removed items with his words, each member's landed change, review and ties, or for a member whose work changes no file what was recorded when it was finished and closed, the target branch at one recorded commit (or the approved heads where changes were handed over), and check results for that commit. [Checking a whole epic](../parts/checking-a-whole-epic.md) states how its answer is kept.

For each thing the description asks it answers met, with where it looked; taken out, naming the removal; not met, with what is missing; or cannot be told, with why. All met or taken out delivers. Not met owes one correction. Cannot be told, where the description reserves the step for a person, waits on the operator; otherwise it asks the Lead Product Manager for the evidence. After two rounds of correction a third not met goes to her, who decides one more round or asks him about scope.

**Check results for the commit it reads.** The session never starts without them. Results of the configured checks, run whole on that commit with the digest of the check set, are taken from a merge queue candidate that landed as it or the scheduled check of the target branch. Any missing are run whole on that commit in a checkout of their own, under the usual limits. A failure is given as it is and starts no repair. A check the machine ended is run once more; ended again or unable to start, the session is told and what rests on it is cannot be told.

**What a failing check keeps.** Built. Where a check or an environment's test that the harness runs here fails, the end of each failing test's output is kept in one file for that run, in `epic-check-output` under the product's state folder, under the same limits, the same hiding of secrets and the same count of files kept as the scheduled check of the target branch. A result taken from the scheduled check carries the file that check kept, or says none was kept. A result taken from a merge queue candidate has none, because it is used only where every check passed. An owed correction names the files, and so do the note on the piece that corrects it and the development manager's step, so the developer starts from the error and need not run the test again to learn it.

**An environment's test, such as the browser test.** For each environment whose test passed in any of the epic's runs (a member's, a removed item's, or a child of either) where no such pass counts for the commit read, because something its test covers changed, the harness runs its install steps and test on that commit, one such test at a time on the machine, at most once per commit. One no run of the epic passed is not run.

Running checks is part of the check: reserved before it starts, looked up after a restart, charged to the epic, and made past its budget.

**How a correcting piece names its check.** On not met, the harness writes in the progress entry that one correction is owed for that check, naming what is missing. On cannot be told with no step reserved for a person, it files a report to the Lead Product Manager, its identifier written first; her recorded handling is the answer. A handling naming the operator for a reason on his list makes the epic wait on him; any other owes one correction naming her reason. The development manager writes the piece naming the epic as parent and the check in an optional field. It is refused where no correction is owed, or where a piece is already written for the correction, with one exception: where that earlier piece was closed, or is no longer in the tracker, before it joined the epic, the new piece is written in its place. The earlier piece is then kept in the correction's list of closed pieces, oldest first, and a piece on that list is refused if it is written for the same correction again. The harness asks the tracker whether the earlier piece was closed before it decides, and makes the replacement only in place of that same piece. The harness writes the piece's identifier into the owed correction, then a note of one fixed form on the item; after a replacement the note is owed on the new piece. Only an owed correction naming the piece makes it a correction; a note alone makes nothing join. A piece correcting a review comment (section 7) is written and replaced the same way.

Refusing every second piece was rejected: once the only piece written for a correction was retired before it joined, nothing could ever settle that correction, and it woke the Lead Product Manager every hour (yoyodyne-aept1). Reopening the retired piece was rejected too, because it was retired for a reason the Lead Product Manager recorded, and undoing that is hers rather than the harness's.

## 7. Review comments and questions about scope: piece 11

- **A change request on a member's open pull request**, where the existing repair from feedback would act on it, is recorded by the forge's identifier, then judged. Judged inside, the existing repair runs once on the same pull request; otherwise no repair and it is a question about scope. This holds while the epic is handed over too: the epic is Working during the repair, and the check of the whole epic is made again on the new heads before it is delivered again, not counted as a round.
- **Merged pull requests** of members are read for comments made after the recorded merge, on the existing schedule and rules, from the naming until the operator ends it. A pull request closed unmerged is not read. With no epic named nothing is read.
- **Feedback after a member closed**, with the epic not delivered, becomes a piece the development manager writes naming the comment and the member, joining only by the joining rule.
- **Feedback after delivery** becomes an item that starts nothing, put to the Lead Product Manager, who asks the operator whether to add it. While any epic is open it starts her pass; with none, it waits on status and is put in front of her next turn.
- Each comment's identifier is written into the progress entry before anything is done with it, so it is acted on once.

**What records the answer on scope.** The harness files the question as a report to the Lead Product Manager naming the epic, the piece and the digest judged, its identifier written into the judgment entry. Her recorded handling is the answer and nothing else counts. A text that differs is judged again only for an edit seen after the handling's time. Each new outside answer files a new question. Her handling decides only whether the operator is asked. Where it names him (the reason is lifting a hold he placed), the harness writes one question itself, two answers to one decision, built from the identifiers with her words as reason: for a piece that never joined, the add puts it in and the remove keeps it out as his recorded no; for a joined piece judged outside after an edit, the add keeps it as it now reads and the remove lets the epic deliver without it. Its identifier is written before it is sent. Where she does not name him, the development manager rewrites the piece, or it stays out.

## 8. What an epic costs: piece 12

An epic's cost is everything attributed to it: its members' runs and reviews, its checks, joining judgments and comment judgments, and the role passes it woke, in provider reported cost. A run reserved for two namings, or a pass woken for several, is shared equally. Cost that cannot be priced is never counted as nothing and never counts toward a limit; it is said beside the figure, as are skipped lines of the cost log where the epic has calls priced from it. Nothing is counted twice, and a removed item's cost stays.

There is no limit unless he sets one. A limit refuses only new starts: ready work, a run he names, the test run that checks whether a hold can lift, and a fresh run or a direct start the development manager decides. A run under way finishes its repairs, review and landing, and an owed check of the whole epic is made, so an epic may end above its limit and status shows by how much. At four fifths status says so.

## 9. When each role runs: pieces 13 and 14

While epic mode is on, the clock starts no role pass. A management role's pass starts only for an event of an open epic that it owes a step for, and every event is a step status names as owed, built from a record and never from words:

- **Lead Product Manager:** a question about scope; a cannot be told whose evidence is hers to name; a third failed check; a cancelled or given up member; a pull request closed unmerged; feedback on a delivered epic while some epic is open; a member whose description and acceptance criteria are both empty; a closed member done in none of the four ways of section 4; a member held in a role's conversation whose broken out pieces have all finished.
- **Development manager:** a stopped member, including one too large to review as one change; a piece to write or rewrite; a call or start whose result cannot be known; a follow-up naming a member that has fallen due; an automatic hold on new work.
- **Architect:** a member held for design or carried in the architect's conversation; an undecided proposal against a design a member needs (it carries needs-design, or its text names the document's path); a document answering a member that a run handed back.
- **Each of those three:** a report or question naming a member and waiting on it; his answer to something it asked about the epic.
- **Reviewer:** each candidate, check, joining judgment and comment judgment as it comes. **Program managers:** none.

Outside those events, while any epic is open: a critical report waiting on one of the three starts that role's pass; one waiting on a program manager, or any report that names a member and waits on one, starts the Lead Product Manager's, as do an intake question waiting on her (rule 10 of section 2) and a landed design or ruling that names build pieces; and a parent document without a link to one of its children for a day starts its owner's, again a day after each pass that completed while [the link is missing](missing-child-links-reach-their-owner.md).

**The steps that needed a record:**

1. A member held in a role's conversation that waits on unfinished pieces broken out of it, or on items it or its source depends on, wakes nobody. Once that work has finished, one with pieces is the Lead Product Manager's to close; any other goes back to its role.
2. An unknown paid call: the harness writes the unknown result and a report's identifier beside the reservation, then files the report to the development manager. Once it is handled, the call is made once more under the same reservation, renewed, keeping the earlier unknown result. A second unknown goes to the Lead Product Manager, and nothing more is sent until it is handled.
3. A step only the operator can take: the role that owes it files a report addressed to no role, carrying in a field of its own one whole `yoyo epic add` or `yoyo epic remove` command for that epic; the harness refuses any other. Status reads the latest such report that role filed about the epic since it was named. Where its command names the member, the step is the operator's: it wakes no role and is no problem on status, which quotes the command and when it was asked. It stops being his when he runs the command, the role files a newer such report without the member, or the Lead Product Manager records what became of the report. A reply that only quotes a command moves nothing.

**Pacing.** Events gather for ten minutes so several cost one pass. A pass that does not settle its event is followed after an hour; after two such passes the event goes to the next role up, and from the Lead Product Manager to status as a problem, where nothing more starts for it. A pass that recorded a document for its events is followed about ten minutes after it ended and does not count toward those two. Sending work back needs a reason of at most 1000 bytes and starts the count again. When every open epic waits on the operator or outside, nobody runs unless a critical report or an automatic hold says so. With no open epic nothing is started. Detecting stops and unhealthy services uses no model and always runs.

**The next pass within a minute.** A role's next pass starts within a minute instead where two or more events wait on it, or where one does and its last pass left more to do and did not fail: at most three times in a row, and not after such a pass that carried nothing out. It counts toward those two like any other.

**What a woken role is sent (piece 14).** An event's pass starts in a session of its own with the role's instructions and memory, its previous pass's account, the whole product intent, the epic's description, the event, the members it concerns and its reports. The rest of the queue and the shipped documentation are read by name.

## 10. Managing work as epics

Not built. The operator gave the direction on November 24, 2026: two or three epics open at once, a standing epic for factory health, and the Lead Product Manager proposing the next epics and choosing among them when he has not answered within 24 hours. The whole design, with its build pieces and what it rejects, is [the standing epic, and epics the Lead Product Manager chooses](standing-and-chosen-epics.md). It changes nothing in the sections above.

## Build pieces not yet built

The letters are kept from before. Pieces A, B, F and G are built and have left this list. Piece D, managing work as epics, moved with section 10 to its own design.

C. **Documents landed with no run, in the conversation's record** (about 250 to 400 lines). Each conversation's record (`internal/runstate/conversation.go`) keeps the latest 64 documents it recorded as landed with no run: the write, document, branch, commit, time, whether the write created it, and up to ten items it answers. The session adds the entry in the same save that marks the write decided, so there is no second writer; a record from before fills its list once from its own log and sets a mark. Epic status reads the list and no event log. Behaviour with no epic named is unchanged.

E. **Code comments that cite the merged designs** are pointed at this design, by section and piece, in the change that next touches each file; until then the piece numbers still lead here.

Neither needs a further ruling under [the rule on new records of waiting work](../decisions/invariants/new-waiting-records-need-a-ruling.md): each record and question is named here.

## Rejected

The main choices rejected, with the constraint that decided each. Every dated ruling's full list is in the retired designs in the history folder.

- **Membership worked out from the tracker,** or from an item's words: anyone who can make a link, set a priority or write a description could then widen what he authorized.
- **Turning epic mode off when the last epic ends:** everything unrelated would start because one epic finished.
- **A role or the scheduler writing his record,** or the progress record holding his words: his act would stop being the authorization.
- **A check of its own in each start path:** paths would disagree and a new one could be forgotten.
- **Reading a missing or unreadable answer as yes:** a damaged file would turn epic mode off silently.
- **Letting an item outside the epic join after a judgment:** work he never named would start. Refusing the start and the link instead is what stopped both slots standing idle on November 26.
- **Judging a piece against the description alone:** every piece of a member he added would ask him again about work he chose.
- **One fixed limit on joining pieces for every epic:** twelve stopped ordinary splitting in a large epic, and a larger number is too loose for a small one.
- **Counting any revision, the words of a close reason, or a mark one role sets alone as finishing a member:** nothing checks it. `delivered_by` and `changes_no_file` count because the harness checks each against another record before it closes anything: the other item's landed change, or the finish recorded by the role that did the work.
- **Reading a role's reply for the command it asks the operator to run:** wording is not a record, and a reply that only quotes a command would move a step to him.
- **A cost limit that stops work under way:** it would leave paid work unfinished.
- **Waking roles by the clock while epics are open:** spend would not follow the work.

## How a reviewer checks it

- With no record, every existing test passes unchanged and everything may start.
- His record has only his commands as writers, each refusing a harness process; the progress files have only their store as writer.
- Each rule of the one decision has a test, each path in the table that rule 5 judges starts nothing for an item outside the epics and starts once it is in, `yoyo review` always starts, and a refused start spends nothing and is counted as section 2 says, across a restart.
- A document outside the open epics is checked and is not rewritten; a revision that only adds links its owner owes to a document's children is published.
- A configured query is read with epic mode on, what it admits starts nothing until it is added to an open epic, and an intake question waiting on the Lead Product Manager starts her pass.
- Each state of piece 8 applies in its order; a cancelled member or an open question is never shown as delivered.
- Each way a member is done counts in its case and not otherwise: a revision does not finish a member no conversation carries; a member carried in a conversation is finished by its own role's landed write, or by `changes_no_file` where that role recorded it finished; a tie is refused unless its item's own change is on the target branch, and counts for nothing once it is not; an escalated run with no change does not count.
- `changes_no_file` is refused, closing and recording nothing, for an item a developer run carries, a retired item, one its role has not recorded finished or that was sent back since, and one in no open epic; an item opened again and closed without it is not counted.
- An epic of two members takes twelve joined pieces and no more, and one of twenty takes forty; a piece that joins leaves the limit as it was; one turned away for the limit alone is judged once there is room.
- An edited piece starts no developer until judged; an existing item never joins by judgment; a link to an open item outside the epic is refused when written and a standing one files one question; the harness's own items for a failing target branch start and join nothing.
- The check of the whole epic runs missing checks and an environment's test once on its commit, charged to the epic and past its budget; a failure starts no repair, and the correction it owes names the file its output is kept in.
- A comment read twice is acted on once; a question to the operator offers two answers to one decision and is sent once; a kept out item is recorded as his no.
- Past its limit an epic starts no member and a run under way still lands; unknown cost is never nothing.
- A step moves to the operator only from a filed report carrying the command, never from a reply's wording; a newer report that does not name the member, the operator running the command, or the Lead Product Manager's recorded handling each take it back.
- No pass starts by the clock; each listed event starts its role's pass from its record; a pass that recorded a document is followed after about ten minutes and is not counted toward moving up.
- Every reservation is looked up before a second send, so a restart pays for no judgment or check twice.
