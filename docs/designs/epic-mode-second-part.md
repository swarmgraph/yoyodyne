---
id: epic-mode-second-part
kind: design
title: 'Epic mode, second part: how an epic ends, what joins it, review comments, cost, and when each role runs'
supports:
    - v1-goals
    - operations-goals
covers:
    - internal/epicscope
    - internal/epicprogress
    - internal/epiccost
    - internal/epicwake
    - internal/maystart
    - internal/cli/epic.go
    - internal/cli/epicjoin.go
    - internal/cli/epicheld.go
    - internal/cli/epicmerged.go
    - internal/cli/epicwake.go
    - internal/cli/epicdocuments.go
    - internal/readmodel/epicstate.go
checked_at: e02a0b39e91babf9e6ef4f67d68143383a298d9c
status: active
revision: 30
changed:
    action: amended
    by: architect
    at: 2026-12-08T02:36:19.492159Z
    reason: 'Splitting the over-limit epic-mode design (yoyodyne-7428), third step: the joining design landed on main e02a0b39 with piece 9 word for word, so this section becomes a pointer to it and keeps its headings for the code comments that cite them. The covers list drops internal/epicjoin, internal/epiccheck and internal/cli/epiccheck.go, which the joining design and the whole-check design now cover. Pieces 10 and 11 become pointers in the next revision.'
approved:
    policy: approvals.designs
    revision: 30
    by: harness
    at: 2026-12-08T02:36:19.492159Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5541, for document-5541.1 under the automatic approval policy
---
# Epic mode, second part

Epic mode (yoyodyne-9k1y) lets the operator name the epics the factory works on, and starts nothing outside them. The first part of the design covers naming an epic, the one decision asked before anything starts, and what status says is held out. It was not published when this was written; what it settled is built, and [the operations guide](../operations.md) describes it. This part covers the rest: what the harness remembers about an epic, how an epic ends, what may join it, how it is checked whole, what happens to review comments, what it costs, and when each role runs. It serves the autonomy goal, because the operator's one act of naming is enough to see an epic through, and the goal that spend follows the work.

The pieces are numbered from 7, after the six pieces of the first part, which are built. Nothing here is built when this is written.

## What it rests on

The record of the epics the operator named (`internal/epicscope`) and the operator's commands (`internal/cli/epic.go`) were read whole at commit 56a0190c2df1, and the one decision (`internal/maystart`) at commit 37ea054b6ee3. The code that splits an item, the repair from pull request feedback, the cost records and the code around recurring passes were not read. A builder who finds that code differing from this text stops and asks the architect.

## The progress record: piece 7 (yoyodyne-9k1y.9)

The record of what the operator named is written only by the operator's commands, and stays so. The harness keeps a second file beside it, `epic-progress.json`. It is written under a lock, whole, to a temporary file that replaces the old one. A file that cannot be read whole is never read as no file.

**One entry for each naming.** An entry is found by the work item and the time it was named, both as the operator's record holds them. An epic that ended and was named again starts with an empty entry. The old entry is kept, and nothing is carried over from it.

For each naming it holds:

- the pieces that joined under the joining rule, each with the member or check it came from, the judgment that let it join, and that judgment's session;
- review comments already acted on, by the forge's identifier, with what became of each;
- each check of the whole epic, with the commit it read and what it found;
- that the epic was delivered, when, and on what evidence;
- each start and each paid call reserved for the epic, what it is for, and its result once known. Where an existing durable record already holds that reservation, such as a run's record, the entry points to it and no second record is made.

### What shows that an entry once existed

Nothing outside the file in today's code can show it, so a third small file does. It lists the namings whose entry has been begun, and nothing else. Only the package that keeps the progress record writes it, under the same lock and in the same whole way.

1. Before the harness first acts on a naming under these pieces, it writes the empty entry, which notes whether the epic was named before this piece landed as far as the harness can tell, then lists the naming as begun, and only then acts. Each write is finished before the next.
2. A naming with neither an entry nor a place in the list has not been begun. It has no joined pieces and no reservations. The one decision judges it from the operator's record alone, and writes nothing.
3. An empty entry that is not in the list is what a stop between the two writes leaves. The harness lists it and goes on.
4. A naming in the list with no entry, or an entry that is not empty and is not in the list, is unreadable. That epic lets nothing start. Other open epics carry on.
5. Either file being there and not readable whole means the decision cannot be made, as with the operator's record. Nothing the decision is asked about starts until the file is mended. The operator's own conversation is still never held.
6. Both files missing together reads as not begun. What that loses is below.

Losing both files loses everything the harness remembered of every naming:

- joined pieces are outside their epic again, so they do not start, and another epic may take one;
- the count toward the limit of twelve and the rounds of correction start again;
- a review comment may be judged again, at the cost of a call. The existing repair keeps its own record of the comments it acted on, and that record is not in these files;
- a delivered epic owes its check of the whole again, and shows Working until it is made;
- a paid call that only these files held may be made twice.

This is accepted. The harness never removes either file, so it can happen only by a person removing both or restoring the folder without them. That person's reach already covers the operator's record beside them, whose loss turns epic mode off. Nothing starts because of it that the operator's record does not name, and every piece that joins afterwards is judged as before. Where the runs of a named epic are older than any entry for it, status says that its progress is missing, so the loss is seen.

Status names an unreadable epic and the file. `yoyo epic end` followed by `yoyo epic start` mends rule 4, because the new naming starts empty. Both commands work on an epic whose progress cannot be read, where the files themselves can be. While epic mode is off neither file is read to decide a start.

### What the decision and the commands read

The one decision reads all three files while epic mode is on. No block a role can write reaches any of them. A role's answer is evidence, and the harness writes the entry only where the rules allow it. The operator's commands never write the progress file or the list.

An item belongs to at most one epic that the operator has not ended, and an epic that was delivered keeps its items until the operator ends it. `yoyo epic start` and `yoyo epic add` already refuse an item that is a member of such an epic. With this piece they refuse one that joined it too, and name that epic. A prerequisite two epics share goes in whichever of them the operator puts it in. Once piece 8 lands it can be moved with `yoyo epic remove` and then `yoyo epic add`.

The check for that and the write that follows are made under one lock. The lock is the one the operator's record has. An operator's act takes it as now, and reads the progress file while holding it. A join takes it too, so that no act of the operator comes between, then the progress lock, always in that order. A join takes the lock without being able to write the operator's record: the record's package offers a function that holds the lock and gives only a reading.

The commands therefore leave no item in two open epics. A file changed or restored by a person could. An item found in two does not start, and status names it and both epics. Ending one of the two epics settles it, or, once piece 8 lands, taking the item out of one.

The files are read again at a restart. Each start and each paid call is reserved before it is made, and a reservation with no result is looked up before anything is sent again. Where the result cannot be known, the epic says so and the development manager decides, as for any run whose result is unknown.

A project that names no epic has none of the three files, and nothing here runs.

## Where an epic stands: piece 8 (yoyodyne-9k1y.10)

The read model works out one state from the records each time. The first that fits applies.

1. **Cancelled:** the operator ended it before it was delivered.
2. **Delivered, integrated:** every member's change is on the target branch, and the check of the whole epic passed.
3. **Delivered, handed over:** the same, for a project where a person merges. Each change is approved and its pull request is open, but at least one is not merged. It becomes integrated when they all are. Where a person closes one unmerged, the epic is open again and Working: the item goes back to the Lead Product Manager, parked, as [the publishing guide](../guides/configuration/publishing.md) says, and that role decides whether to drop it, revise it or admit it again.
4. **Working:** any member is running or ready, the check of the whole epic is owed, or a role owes any step: a decision about a stopped member, a cancelled or given up member, a closed pull request, a question, missing evidence, a third failed check, or a piece to be written or rewritten. A member that is ready only because the budget refuses its start does not count as ready here.
5. **Out of budget:** nothing under way remains, and the next start is refused by the epic's budget.
6. **Waiting on the operator:** everything left waits on an answer or a step only the operator can give, for a reason on the closed list.
7. **Blocked outside the factory:** everything left waits, and at least one wait is on something other than the operator: a provider, the forge, another person, or an item outside the members. Where some of what is left waits on the operator as well, this is still the state, because the operator's answer alone would not let the epic finish. Status names every wait, the operator's included, so the answer owed is not hidden.

While it is Working, status names each step owed and the role that owes it. Here and below, a member is an item in the epic, whether the operator named it or it joined.

A check of the whole epic whose answers include both a step the description reserves for a person and a plain cannot be told owes both: the operator's step, and the Lead Product Manager's question about the missing evidence. Neither replaces the other. The epic is Working, because she owes a step, and status names the operator's step beside hers. Ruled on November 26, 2026, from the reviewer's note on piece 10c (yoyodyne-9k1y.12.3).

### When a member is done

Ruled on November 26, 2026, for yoyodyne-9k1y.22, and widened on December 5, 2026, for the fix to epic status for ruling and design members (yoyodyne-ifd.428.240). Only the two delivered states and cancelled finish an epic. A member is done in one of three ways, read from the records each time.

1. **Its change is on the target branch,** however it got there: through the merge queue, merged on the forge outside the queue, or merged by hand. What shows it is a commit the harness recorded for that member, contained in the target branch at the commit the read model reads: the approved head of the member's run, or the merge commit of its pull request as the harness recorded it when it confirmed the merge. The forge reporting a merge is not enough on its own, and neither is a commit on the branch that no record ties to the member. A member whose pull request the harness has not yet confirmed as merged is shown as waiting for that confirmation, not as closed without a change. The read model asks the forge nothing itself.

   **A member whose work is a design or a ruling has a document as its change,** and it is done this way when a revision of a document that answers it has landed. What ties the two is the run that published that revision. The harness records in that run, from the moment the document was written, each item the document answers: the items its owner named as answered, and the item its revision reason names by its first word. It also records the commit the document landed as. The run counts for the member where it names the member as answered and its landing commit, or another commit the harness recorded for it, is contained in the target branch at the commit the read model reads, by the same test as a member's own run. A document can also land with no run of its own: the harness found it already on the target branch, or the operator recorded it as landed by hand. Then the owning conversation's record of that landing, which names the document write and the commit, ties it to the items that write answers. Where the documents are kept in a companion intent repository the read model cannot read, the recorded landing stands, because the harness read the file at that commit when it recorded it. Status names the document and the commit, for example: done, its ruling, document blocked-list-groups, landed on main as commit 9b1967f8.

   Only answering counts. A document that names only the epic, or lists the member only as code it covers, does not finish the member. Neither does a revision written and not yet landed, and nothing is read from a document's text or an item's close reason. A closed member whose only document is written and not landed is put to the Lead Product Manager as any closed member without a landed change is, and status names the waiting document beside it, so she can see it is on its way.
2. **Its item is judged by its summary and the reviewer approved it.** Nothing in the tracker marks such an item. It is read from the item's run: the run ended complete, the reviewer approved it as that item's work, and it recorded no change and no pull request.

   **A member whose whole work is a check that changes no file is done this way and no other.** Ruled on December 6, 2026, for the bug that counted such a member as closed without a landed change (yoyodyne-nmcq). An example is the dashboard epic's piece that records a passing browser check on main (yoyodyne-9515.5): its run changed nothing and the harness recorded the browser suite passing 98 of 98. Such a member is done when its run ended complete with no change and the reviewer approved it, having been shown every environment test result the harness recorded for that run on the commit under review. A passing check is not a fourth way to be done. Checks passing says the commands passed, not that the item asked for nothing more, and only the reviewer judges that. A run the reviewer escalated does not count, even where a role later closed the item on that run's record, because nothing is read from a close reason.

   Where the reviewer was not shown a result the harness had recorded, the fault is in the reviewer's evidence and is mended there: the evidence for a run with no change shows each environment test result recorded on the commit the review is of, which for an empty change is the commit the run started from. Until it is mended, such a member is put to the Lead Product Manager as closed without a landed change, as any is. She admits it again, and the next run, approved, finishes it. A run that changes nothing costs a few minutes, and the operator is not asked.
3. **It is closed and every child it holds is done.** A member with child items in the tracker counts as done where it is closed, holds at least one child, and every child counts as done by these same three ways, at any depth. The children are not members because of this. They start nothing, join nothing, do not count toward the twelve, and membership is still never worked out from parent links: this rule says only when a member's own work is finished, never what may start. The check of the whole epic is given each child's landed change as part of that member's.

A member closed with none of these is not done, and status names it, with any child that is not done, as closed without a landed change. A member still open whose child is open is not done either. That child is outside the members and does not start, so status names it as the wait, as for a prerequisite outside the members, and the operator may add it.

An item the operator took out is no longer a member and is not waited for. A member cancelled or given up by a role, or with an unanswered question, leaves the epic open and is named. It is never shown as delivered.

**What the read model does.** The fix for ruling and design members (yoyodyne-ifd.428.240) is built. The run index keeps, for each document run, the items it answers, and its format moved on so the index was rebuilt from every run record; documents that landed before the fix, such as the ruling on grouping the Blocked list (yoyodyne-sg5o), are found that way. The run store lists the document runs that answer one item. Epic status (internal/readmodel/epicstate.go and internal/readmodel/epicdocuments.go) counts a closed member finished by its own runs first, then through those document runs, then through the conversations' records of documents landed with no run, and names the document and the commit that counted it. A member whose work is only a check needs nothing new in the read model: approvedSummary in internal/readmodel/epicstate.go already counts its approved run.

For the last of those, status today reads every conversation's event log, once per status reading and only when some closed member is not counted done another way. The reader passes over lines of other kinds without decoding them, but it still reads every byte, and the busiest logs are tens of megabytes while the dashboard reads status often. The answer is right; the cost is the problem. The piece below replaces it.

**Keeping the documents landed with no run,** one follow-up piece after yoyodyne-ifd.428.240, sized at about 250 to 400 changed lines with its tests:

- Each conversation's record (internal/runstate/conversation.go) gains a list of the documents that conversation recorded as landed with no run of its own. Each entry holds the write, the document, the branch, the commit, when it was recorded, and the items the write answers: the items its owner named as answered, the item its revision reason names by its first word, the items its publication record answers, and the items tied to it since. At most ten items per entry, as a write may answer at most ten. The record keeps the latest 64 entries. A member whose landing has fallen off that list is put to the Lead Product Manager as now.
- The conversation's session adds the entry where it records the landing today (settleLanded and MarkLanded in internal/chat/documentlanded.go), and the entry is saved in the same save that marks the write decided. It is the record's own writer through its own way of saving, so there is no second writer. If the process stops after the landing event is written and before that save, the write is still undecided when the session next opens, the landing is found again, and the entry is added then.
- A record written before this piece has no list and no mark saying it was filled. The session that opens such a record reads its own conversation's log once for the landings, drafts and ties the reader uses today, fills the list, sets the mark, and saves. Nothing else fills it.
- Epic status reads the list from the conversation records it already reads for waiting documents, and reads no event log to find a landing. A conversation whose record has not been filled yet contributes no landings until it next opens; a member that needed one stays named for the Lead Product Manager until then.
- Tests cover: a landing recorded by the harness and one recorded by the operator, each found by status from the record alone; a record written before this piece filled once from its log and not read again; the list kept to its latest 64; and status making no event log read for a member that is not done. make test passes.

This needs no ruling under [the rule on new records of waiting work](../decisions/invariants/new-waiting-records-need-a-ruling.md): it is a field added to an existing record, written only through that record's existing way of saving, and it holds no waiting work, only what already landed.

Rejected for the follow-up: keeping the log reading, because its cost grows with every log and falls on every status reading; a separate file of landings, because it would be a new record with a writer of its own beside each conversation's; a cache inside the reading process, because each process starts cold and the dashboard, the command line and the roles read status in different processes; and reading the landings from the documents' text on the branch, because only an answering record the harness wrote may finish a member.

A builder who finds that a conversation's record of a document landed with no run does not keep what the write answered stops and asks the architect, rather than reading it from the document's text.

**The fix for members whose work is only a check** (yoyodyne-nmcq) is one piece in the reviewer's evidence, not in epic status. The account of environment results given to the reviewer (describeEnvironmentEvidence in internal/orchestrator/environmenttests.go) shows only results recorded at the run's submitted commit. The piece makes a run with no change show the results recorded on the commit it started from, which is the commit under review, and shows a result recorded before the review began even where it arrived after the evidence was first gathered. Tests cover: a run with no change and a passing environment test shows that result to the reviewer; an approved such run counts its member done in epic status; a run with no change the reviewer escalated does not; and a member closed with no run, change or document is still named. make test passes. It is sized at about 150 to 300 changed lines with its tests. A builder who finds the result missing for another reason than the commit it was recorded on stops and asks the architect.

Rejected for members whose work is only a check: counting any run with passing checks and no change, because that finishes work nobody reviewed and the brief says nothing lands unreviewed; counting a run the reviewer escalated once a role closes the item on its record, because that reads the close reason or needs a mark a role sets; and a new record of such work, because the run already records everything needed and the rule on new records of waiting work would apply.

Rejected for the fix itself: a fourth way to be done, because a document is a ruling member's change and one test for a change on the branch is easier to check than two; reading the close reason or the document's text, because anyone who writes either could then finish a member; requiring a run of the member's own, because work done in a role's conversation never has one; and a mark a role sets on the item when it closes it, because that is a second record a role writes and can get wrong, where the harness already records what a document answers.

**A cancelled or given up member is the Lead Product Manager's to decide**, and so is one whose pull request a person closed. That role admits the item again, or has the development manager write a piece in its place, which joins by the joining rule as a split of that member. Such a member counts as done when that piece is. Where the epic should be delivered without the item, only the operator can take it out, because the operator named the epic and it holds everything else back until it ends. The operator is then asked, for the reason of lifting a hold the operator placed, with the command that does it.

### An epic the operator has ended

The state of an ended epic is worked out from what stood when the operator ended it. Nothing recorded later changes it.

A question to the operator is recorded without a time. The time is in the log of the conversation that put it, and the read model may look there while an ended epic with a delivered entry is shown, and at no other time. A question whose time cannot be found is left out, because nothing shows that it stood when the epic was ended. This applies to an ended epic only: an unanswered question counts in an open epic whether or not its time is known.

### Taking one item out

`yoyo epic remove <epic> <item> --words <text>` is the operator's act and is built in this piece. A new work item for it would be outside the named epic and could not start without the operator.

- **Who.** It is refused to a process the harness launched for a role or started itself, as the other acts are.
- **What it writes.** The epic's entry in the operator's record gains a list of removed items. Each has the item, when it was taken out, the words, and, where it was a member in that record, when and by which act it had been put in. A member in that record leaves its list of members in the same write. The words are required and bounded as the other words are, because the check of the whole epic is given them.
- **A piece that joined.** The command writes the removed list and not the progress file. A joined piece is in the epic unless it is in the removed list, and one that is there cannot join again. It still counts toward the twelve.
- **Putting one back.** `yoyo epic add` puts a removed item back as a member. The removed list keeps the earlier act as history, and the item is in the epic because it is a member.
- **What it refuses.** An epic never named or already ended, an item that is not in the epic, and empty words. Where the epic's progress cannot be read, a member in the operator's record can still be taken out, and any other item is refused with that reason.
- **What it changes.** The item may be taken by another epic. A run under way for it is treated as any run outside the named epics is: it waits with its work kept the next time it asks the one decision. What it already cost stays counted. Pieces that came from it stay, and the command prints each with the command that takes it out.
- **The state.** A check of the whole epic that did not pass before the removal is made again, and that one does not count as a round of correction. A delivered epic stays delivered.

A record without removals is written exactly as today. A build older than this piece refuses a record that has one, so it starts nothing, which is the safe side.

### The rest of piece 8

Until piece 10b (yoyodyne-9k1y.12.2) lands, an epic whose members are all done shows Working and says the check of the whole epic is not built yet. Once it lands, status names that check as owed or under way instead.

The delivered entry in the progress record is evidence, and the state is still worked out from all the records. An epic opens again when the operator adds a member after it was delivered, or when a person closes one of its pull requests unmerged. The old delivered entry is then kept as history and no longer counts.

A suggestion found during an epic is filed and admitted as today. It starts nothing, wakes nobody and is asked of nobody. Its record names the epic during which it was found, and `yoyo status` counts such items beside the work held out. A critical report still goes where it goes today. No second list is kept.

### What else a reviewer checks in piece 8

Beside the list for piece 8 at the end of this document: an epic with one wait on the operator and one outside is blocked outside the factory and both waits are named; a member closed with no landed change is done where its approved, complete run recorded no change and no pull request, and not otherwise; an ended epic keeps the state it had when it was ended, and a question whose time cannot be found does not change it.

For the ruling on when a member is done: a member whose pull request was merged on the forge outside the queue, with its merge commit recorded and on the target branch, is done; one whose merge the harness has not confirmed is shown as waiting for that confirmation and not as closed without a change; a closed parent whose children all landed, none of them members, is done, and its children start nothing and do not count toward the twelve; a closed parent with one child closed and nothing landed is not done and names that child; a member closed with no landed change, no approved run and no children is still named. A check whose answers include an operator's step and a plain cannot be told keeps both, and status names both.

## What may join an epic: piece 9 (yoyodyne-9k1y.11)

Piece 9 moved on December 7, 2026 to its own design, [Epic mode: what may join an epic without the operator](epic-mode-joining.md), word for word. That design is where its rules are stated and changed: the five acts by which a new piece may join, the limit of twelve, and the judgment that decides it. The headings below are kept so that code comments naming them still lead somewhere; each points to the same heading in that design.

### A piece split from a member

Now in [the joining design](epic-mode-joining.md), under the same heading.

### An item outside the epic that could block a member

Now in [the joining design](epic-mode-joining.md), under the same heading.

### A piece edited after it joined

Now in [the joining design](epic-mode-joining.md), under the same heading.

### A finding admitted while epic mode is on

Now in [the joining design](epic-mode-joining.md), under the same heading.

### A build piece a member's design names

Now in [the joining design](epic-mode-joining.md), under the same heading.

## The check of the whole epic: piece 10 (yoyodyne-9k1y.12)

When every member is done, the harness starts one reviewer session that did none of the work. It is given the epic's description as it was copied when the operator named it; the items the operator took out, with the words; each member's landed change and review; the target branch at one recorded commit, or the approved heads where changes were handed over; and the results of the project's declared checks on that commit, as the first subsection below says.

It answers for each thing the description asks: met, with where it looked; taken out by the operator, naming the removal; not met, with what is missing; or cannot be told, with why. Taken out is an answer only for what a removed item would have given, and it does not keep the epic from being delivered.

- **All met or taken out:** the epic is delivered, and what was taken out is shown beside it.
- **Not met:** the development manager writes one correcting piece for what is missing, as the second subsection below says. It joins under the joining rule, judged by a different session. The check is made again when it lands.
- **Cannot be told:** where the description itself reserves the step for a person, the epic waits on the operator for that step. Otherwise the Lead Product Manager says what evidence is missing, and the development manager writes the piece that gives it.

After two rounds of correction, a third answer of not met goes to the Lead Product Manager, who decides on one more round or asks the operator about scope.

`yoyo epic start` refuses an epic whose description is empty, and says so. It refuses no other description, because no code can tell whether words ask for something that can be checked. A description that asks for nothing checkable shows itself as cannot be told, and the Lead Product Manager then says what evidence would settle it.

### Check results for the commit it reads

Ruled on November 26, 2026, for piece 10b (yoyodyne-9k1y.12.2).

The session is never started without results for the commit it reads. Before it starts, the harness looks for results of the project's configured checks, run whole, on that exact commit and recorded with the digest of the check set: from a merge queue candidate that landed as that commit, or from the scheduled check of the target branch on it. Where every configured check has such a result, those are given. Where any has none, the harness first runs the configured checks whole on that commit, in a checkout of its own, under the same limits on how many checks run at once and how long one may take as any other check. Where changes were handed over and the session reads approved heads, the same is done for each head.

- A check that fails is a result, given to the session as it is. It does not stop the check of the whole epic and starts no repair.
- A check ended by the machine running it is run once more. Ended again, or unable to start, the session is told that it could not run and why, and whatever the description asks that rests on it is answered cannot be told.
- Running them is part of the check of the whole epic. It is reserved in the epic's progress before it starts and looked up before it is started again after a restart, it is judged by the same rule as that session in [the first part](epic-mode-first-part.md), it is charged to the epic, and it is made even past the epic's budget.
- A project that declares no checks gives none, and the session is told so.

Rejected: answering without results, because most of what a description asks is shown only by running the code, so the check would answer cannot be told and the Lead Product Manager would be asked for evidence the harness could have made; giving the last results of each member's own change, because those ran on other commits and say nothing about the members together.

#### An environment's test, such as the browser test

Ruled on December 7, 2026, for the dashboard epic's final check (yoyodyne-3wks), from the code at main d2c49886. Widened the same day for yoyodyne-uqte: a pass in the run of an item the operator took out of the epic counts the same as a member's.

The configured checks run above include the full test suite, because the setting that narrows tests to changed packages is empty outside a developer run. What they do not include is a test a project declares for an environment, such as the dashboard's browser test. Today the check gives such a test only from a member's run, and only where nothing the test lists as covered differs between the commit it ran on and the commit the check reads (`stands` in `internal/epiccheck/given.go`). A pass on an earlier commit that does not count leaves the session with no result, so the check answers cannot be told for what that test shows.

In what follows, the epic's runs are a member's run, the run of an item the operator took out of the epic, and a child run either of them holds. A pass in the run of an item the operator took out is treated exactly as a member's pass: it counts by the same rule, and where it does not count it still tells the harness that the epic used that environment.

1. **When it runs.** For each environment whose test passed in any of the epic's runs, where no such pass counts for the commit read, the harness runs that environment's test itself on that commit before the session starts. An environment whose test none of the epic's runs passed is not run: nothing in the epic used it. Where a pass from the epic's runs counts, it is given as now and nothing is run.
2. **How it runs.** In a checkout of its own at that commit, the same way a developer run runs it: the environment's install steps first, then its test, under the test's time limit and the limit of one such test at a time on the machine. Where changes were handed over and the session reads approved heads, the same is done for each head.
3. **Recorded before it starts.** It is reserved in the epic's progress entry beside the configured checks before it starts, and looked up there before it is started again after a restart, so a restart runs it once. It is charged to the epic and made even past the epic's budget, as the configured checks are.
4. **Results.** A pass is given to the session as a pass on that commit. A failure is given as it is, plainly, as what the epic lacks, and starts no repair. An install step or a test that could not run is run once more if the machine ended it; otherwise, or ended again, the session is told it could not run and why, and what rests on it is answered cannot be told.
5. **Cost.** At most one run of each environment's test for each commit a check reads, and only where no pass from the epic's runs counts.

Rejected: running the browser test on main every day, because it would spend whether or not any epic needed it, and a daily result would still not be for the commit the check reads; widening what counts as a pass to a commit where covered files changed, because such a pass says nothing about the commit read; counting only a member's pass, because the work on the dashboard epic's own browser test ran as an item the operator had taken out, and its check could then answer only cannot be told; asking the Lead Product Manager for the evidence, because the harness can make it, and asking for it routes work to a role that would only start the same test.

A reviewer can check: an environment whose pass from the epic's runs counts for the commit read is not run again; one whose pass does not count is run once on that commit, after its install steps, under its time limit and the one-at-a-time limit, and its result given to the session; one none of the epic's runs passed is not run; the pass of an item the operator took out is treated the same as a member's, both where it counts and where it only shows the environment was used; a restart after the run is reserved does not start it twice; a failure starts no repair and is named to the session; the run is charged to the epic and made past its budget.

### How a correcting piece names the check it came from

Ruled on November 26, 2026, for piece 10c (yoyodyne-9k1y.12.3). The joining code reads the progress record, never the words of a note.

1. When a check answers not met, the harness writes in the epic's progress entry, beside that check, that one correction is owed for it, naming what is missing. When a check answers cannot be told and the description does not reserve the step for a person, the harness asks the Lead Product Manager for the missing evidence as point 2 says, and writes the owed correction only once her answer is recorded.
2. The question is a report addressed to the Lead Product Manager, filed by the harness, naming the epic, the check, its commit and what could not be told. Before it is filed, its identifier is written beside the check in the progress entry, as for a question about scope. Her answer is her recorded handling of that report, and nothing else counts, whatever a note or the item says. Where the handling records that only the operator can act, for a reason on the closed list, the epic waits on the operator for that step and no correction is owed. Otherwise the harness writes the owed correction beside the check, naming the evidence as her handling's reason states it and when the handling was recorded. Until the handling is recorded, or while it cannot be read, nothing is owed, and the epic is Working with that step named as hers. One check files one such report.
3. The development manager writes the piece with the action that creates an item under a parent, naming the epic as the parent and the check the piece corrects. The action gains one optional field for that. The harness refuses it, and says why, where no correction is owed for that check or one has already been written for it.
4. On creating the piece, the harness writes its identifier into the owed correction in the progress entry first, and then writes on the item a note of one fixed form naming the epic, the check and its commit, as it writes the split note. A stop between the two writes leaves the entry naming the piece and no note, and the note is written at the next reading.
5. The joining code treats a piece as a correction only where an owed correction in the progress entry names it. The note is for people to read. A note that no entry matches makes nothing join.
6. A correction asked for in review of a member's change, in piece 11, works the same way: the owed correction names the member and the forge's identifier of the comment, and the action's field names the comment.

The action that creates items and the code that writes the split note were not read for this ruling. A builder who finds either differing from it stops and asks the architect.

A reviewer can also check: a check that cannot be told, with no step reserved for a person, files one report to the Lead Product Manager and owes nothing until its handling is recorded; a handling that names the operator's reason makes the epic wait on the operator and owes nothing; any other handling owes one correction naming its reason, and the development manager's piece for it joins only after its judgment.

Rejected: reading the check from the item's words, because anyone who can write an item could then make it join; the harness writing the piece itself, because the development manager writes every piece, as the joining rule says; a command for the Lead Product Manager to name the evidence, because her handling of a report already records a decision and its time.

### What records the answer on scope

Ruled on November 26, 2026, for piece 10d (yoyodyne-9k1y.12.4), and used by piece 11.

1. A question about scope is put to the Lead Product Manager as a report addressed to that role, filed by the harness, naming the epic, the piece and the digest of the text judged. The report's identifier is written into the piece's judgment entry in the progress record.
2. The answer is that role's recorded handling of the report: what was decided, and when it was recorded. Nothing else counts as the answer, whatever a note or the item says.
3. A text that differs from every text judged inside makes a new judgment only once that handling is recorded, and only for an edit seen after the handling's time. An edit seen before it makes no call, and the piece waits. Where the answer is that the epic can be delivered without the piece, the piece waits, and status says that only the operator can take it out, as piece 8 says.
4. Each new judgment of outside, or cannot tell, files a new question, so each answer is to one judged text.
5. **Whether the operator is asked.** Ruled on November 27, 2026, for piece 11d (yoyodyne-9k1y.13.4), from the question its developer raised in run run-23984d35df689a3c64e637df2455836c. Her handling decides only whether the operator is asked: it names him, for the reason of lifting a hold he placed, or it does not. The harness reads nothing from her words to choose a command. Where she does not name him, the development manager acts on what her handling says: a piece rewritten is judged again under point 3, and a piece she leaves out stays outside and starts nothing.
6. **What the harness asks him.** Where she names him, the harness writes the one question itself, building each command from the identifiers, and gives her words beside it as her reason. Every question offers two answers to one decision, yes and no. What each answer does depends only on where the piece stands:
   - a piece that never joined is offered `yoyo epic add <epic> <piece>`, which puts it in, or `yoyo epic remove <epic> <piece> --words <text>`, which keeps it out, records his words as his answer, and takes the question off every list; `yoyo epic add` can still put it in later. While he has not acted, it stays outside and starts nothing;
   - a piece that joined, whose edited text was judged outside, is offered `yoyo epic add <epic> <piece>`, which keeps it as it now reads, because an item the operator added is never compared again, as the rule for an edited piece says; or `yoyo epic remove <epic> <piece> --words <text>`, which lets the epic be delivered without it. While he has not acted, the piece waits.

   One piece gets one question. Its identifier is written in the piece's judgment entry before it is sent, so a restart sends nothing twice. The other members carry on meanwhile. Where piece 11 says the question carries the command that adds the piece, this point says what it carries.
7. **What was built for piece 10d.** A joined piece whose answer is that the epic can be delivered without it is the second case of point 6. Its question now offers the add as well as the remove, so the operator may keep the piece; nothing else of what was built changes.
8. **A piece kept out.** Built for yoyodyne-ye2x. `yoyo epic remove` accepts an item that never joined only where the harness asked the operator whether it belongs in the epic, under point 6 or under point 6 of the subsection on a finding admitted while epic mode is on; any other item not in the epic is still refused. The removal is recorded in the epic's list of removed items, marked as kept out, with his words and the time, and with no time or act of being put in, because it never was. It makes no earlier check of the whole epic out of date, because it took nothing out of what was checked. Once he has answered either way, the question leaves `yoyo status` and every list.

Rejected: a separate command or record for the answer, because the handling of a report already records the decision and its time; reading the answer from a note, because any role can write a note; choosing which command to offer from her words, because the harness decides nothing by reading words; giving her wording to the operator as the question, because the command would then be whatever she wrote; offering only the remove for a joined piece, because the operator may want the edited piece kept, and only his add keeps it; offering only the add for a piece that never joined, because nothing then recorded his no, and the question stayed on every list for good.

A reviewer can check: a handling that does not name the operator sends him nothing; one that names him for a piece that never joined sends one question offering the add and the remove as two answers, built from the identifiers; one for a joined piece judged outside after an edit offers the add and the remove as two answers to one question; the add of such a piece stops it being compared; the remove of a piece that never joined records it as kept out, leaves an earlier check of the whole epic standing, and takes the question off every list; the remove of an item not in the epic that the operator was never asked about is refused; a restart after the question's identifier is written sends no second question; with no epic named, nothing here runs.

### What a reviewer checks in piece 10

Beside the list for piece 10 at the end of this document: where a result for every configured check on the commit exists, no check is run; where one is missing, the checks run on that commit before the session starts, are charged to the epic, and run past its budget; a failing check is given to the session and starts no repair; a check that cannot run is named to the session; a restart between reserving the checks and their result starts them once. A piece created naming a check for which a correction is owed joins only after its judgment, and its link is in the progress entry; the same action naming a check with no owed correction, or a second piece for one, is refused; a note of the fixed form with no matching entry makes nothing join. An edited piece judged outside makes no call before the handling of its question is recorded, and makes one for the first edit after it.

## Review comments and questions about scope: piece 11 (yoyodyne-9k1y.13)

Piece 11 waits for piece 10 as well as piece 9, because adding to a delivered epic needs a delivered epic.

- A change request on a member's open pull request is judged before its repair starts. The harness records the forge's identifier of the comment first, then reserves the judgment. The reviewer session of the joining rule is given the copied description, the member and the comment. Judged to ask only for what they already ask, it goes through the repair from pull request feedback that exists, on the same pull request, once. Otherwise no repair starts and it is a question about scope. Whose comments are accepted is as the existing repair decides.
- Feedback after a member closed, while the epic is open, becomes a new visible piece naming the comment and the member, written by the development manager. It joins only by the joining rule.
- Feedback after the epic was delivered becomes a visible item that starts nothing. It is put to the Lead Product Manager, who asks the operator whether to add it. Adding it with `yoyo epic add` opens the epic again. While any epic is open, such feedback starts a pass of that role. With none open it waits: status shows it beside the delivered epic, and it is put in front of that role's next turn of any kind, including one the operator's own message starts.
- A request for something new is a question about scope, however it was worded. The harness decides nothing by reading words.

The Lead Product Manager answers a question about scope first. The answer may be that the epic can be delivered without the piece, or that the piece should be rewritten to fit. The development manager then rewrites it and it is judged again. Adding what the description does not cover is the operator's. Naming an epic is a hold the operator placed on everything else, and adding an item lifts it for that item, so the reason is lifting a hold the operator placed, and the closed list does not change. For a question about scope that comes from review, as in the bullets above, the operator is asked only where the epic cannot be delivered without the piece, or where a person asked for it in review. One question is asked for one piece, with the command that adds it, and the operator may ask about it before answering. The other members carry on meanwhile. Anything else is a suggestion.

Two other cases put a question to the operator directly, without asking the Lead Product Manager first, because she wrote the item being judged: a finding admitted while epic mode is on, and a build piece a member's design names. Where either is judged outside, or the reviewer cannot tell, or twelve pieces have already joined, or it reaches an open item outside the epic, the harness writes one question to him as point 6 of [the subsection on a finding admitted while epic mode is on](#a-finding-admitted-while-epic-mode-is-on) and point 6 of [the subsection on a build piece a member's design names](#a-build-piece-a-members-design-names) say. Nothing here changes either rule.

### Which pull requests are read, and for how long

Ruled on November 27, 2026, for yoyodyne-9k1y.13, from the question its developer raised in run run-2bec8524f8d5898eb3e9556f99361af5. Every reader of pull request feedback today skips a pull request that is no longer open, so without this nothing would find feedback after a member's change merged.

1. **Open pull requests.** Piece 11 adds no reader for an open pull request. A change request is judged under the first bullet above only where the existing repair from pull request feedback would act on it, which today means a pull request waiting for a person to merge it. A comment the existing repair does not act on, such as one on a merge queue candidate, is left as it is today.
2. **Merged pull requests.** While a naming is open, the harness also reads the comments on each member's merged pull request: the one whose merge commit the harness recorded for that member, as the subsection on when a member is done says. It reads them on the same schedule as the existing reader of open pull requests, with the same rule for whose comments are accepted and which count as feedback, and only comments made after the merge the harness recorded. A pull request closed unmerged is not read, because piece 8 already gives it to the Lead Product Manager. A member done with no pull request has nothing to read.
3. **For how long.** Until the operator ends the naming, whether or not the epic was delivered, because a delivered epic keeps its items until it is ended. With no epic named, or once a naming has ended, no merged pull request is read and every reader works as today.
4. **Which bullet applies.** It is decided when the comment is read, from where the epic stands then. A comment on an open pull request is the first bullet. A comment on a merged pull request while the epic is not delivered is the second. A comment on a merged pull request once the epic is delivered, integrated or handed over, is the third.
5. **Once only.** The comment's identifier is written into the epic's progress entry before anything is done with it, as for every comment. A comment read twice, or read again after a restart, is acted on once.

### A change request while the epic is handed over

Ruled the same day for the same item. A change request on a member's pull request that is still open is the first bullet, also when every member is approved and the epic shows Delivered, handed over. The person asking is reviewing work the operator named, so it is judged and, judged inside, repaired once on the same pull request by the existing repair. While the repair is under way the epic is Working and status names the repair. When the repaired change is approved, the check of the whole epic is made again on the new approved heads before the epic is shown as delivered again. That check is not a round of correction. Judged outside, or where the reviewer cannot tell, no repair starts and it is a question about scope, as above.

Rejected: treating such a change request as feedback after delivery, because the change has not merged, and the person's review would then wait on the Lead Product Manager and the operator for work the description already asks; reading merged pull requests for a fixed time after each merge, because a delivered epic's members stay its own until the operator ends it, and a fixed time would drop feedback the operator still expects to be seen; reading merged pull requests with no epic named, because that would change every project that names none.

The readers of pull request feedback in internal/orchestrator were not read for this ruling; it rests on the developer's account of them. A builder who finds that the harness keeps no merge commit for a member's merged pull request stops and asks the architect.

A reviewer can check: a comment made after a member's pull request merged, while the epic is open and not delivered, becomes one piece naming the comment and the member; the same comment after delivery becomes one item that starts nothing; a comment made before the merge is not read again; a pull request closed unmerged is not read; after the operator ends the naming, and with no epic named, no merged pull request is read; a change request on an open pull request of a handed over epic is judged, repaired once on the same pull request, and the check of the whole epic is made again before the epic is shown as delivered again; a restart acts on no comment twice.

## What an epic costs: piece 12 (yoyodyne-9k1y.14)

An epic's cost is the sum of what is attributed to it: every provider call of its members' runs and reviews, its checks and joining judgments, and each role pass it woke. A pass woken for two epics is shared equally between them. Calls whose cost is unknown are counted and shown as unknown, never as nothing. Nothing is counted twice.

`yoyo epic budget <epic> <amount>` sets a limit, and there is none unless it is set. It is kept in the record only the operator's commands write. It is measured in provider reported cost, which status names. Calls with unknown cost are shown beside it and do not count toward it. The limit stops new starts only. Work already started finishes its repairs, its review and its landing, and a check of the whole epic that is owed is made. The epic may therefore end above its limit, and status shows by how much. At four fifths of the limit status says so. Raising it is the operator's command.

Role passes are counted once piece 13 lands, and checks and joining judgments once pieces 10 and 9 land. The tests for those costs belong to those pieces.

## When each role runs: piece 13 (yoyodyne-9k1y.15)

Today, while epic mode is on, the one decision lets a pass of the Lead Product Manager, the development manager or the architect start whenever any epic is open, so the clock still starts them. It refuses those passes when no epic is open, and refuses a program manager's pass always. This narrows the first case only, and that rule applies as it is until this piece lands. With this piece, a role's pass is not started by the clock. It is started by an event of an open epic that the role owes something for.

- **Lead Product Manager:** a question about scope; a check of the whole epic that could not tell, where the evidence is that role's to name; a third failed check; a cancelled or given up member; a member's pull request closed unmerged by a person; feedback on a delivered epic, while any epic is open; a member with no description to build from.
- **Development manager:** a stopped member, including one whose change was too large to review as one change; a piece to write, whether a correction, the missing evidence, a replacement, or the piece for feedback on a closed member; a piece to rewrite after the Lead Product Manager's answer on scope; a paid call or a start whose result cannot be known; a follow-up of a member that fell due; an automatic hold on new work, whatever caused it.
- **Architect:** a member held for design or carried in the architect's conversation; a change proposed to a design a member needs; a document that answers a member and that a run handed back.
- **Each of those three:** a report or a question waiting on that role that names a member, an operator's answer to something that role asked about the epic, and a member's ordinary comment where an existing rule gives it to that role.
- **Reviewer:** a candidate, a check of the whole epic, a joining judgment, or the judgment of a review comment, as each comes.
- **Program managers:** none.

Every step these pieces give a role is in this list. A builder who finds one that is not stops and asks the architect, because nothing else would start that step.

While any epic is open, a critical report that waits on one of the first three roles starts a pass of that role even when it names no member, because waiting could cost more than the pass. One that waits on a program manager starts a pass of the Lead Product Manager instead, who may handle any report. A report that names a member and waits on a program manager goes the same way, whatever its severity. Any other report waiting on a program manager stays on that list.

Events are gathered for ten minutes, so several at once cost one pass. An event is settled when its cause is: the stop decided, the design landed, the question answered. A pass that ends without settling one is started again after an hour. After two such passes the event goes to the next role up, and from the Lead Product Manager to status as a problem.

One exception, ruled on December 3, 2026 for yoyodyne-c0wj. A pass that ends at its turn limit having published or recorded at least one document for the events that woke it is moving that work forward, though it did not finish. The next pass for those events then starts about ten minutes after it ends, not an hour, and it does not count toward the two passes after which an event moves to the next role up or to status. A pass that records no document for them keeps the hourly rule and counts as before. Rejected: counting every pass alike, because a role working through many documents one at a time would be sent up and then to status while it was making progress.

When every open epic waits on the operator or on something outside, no event is owed and nobody runs. A critical report or an automatic hold still starts its pass then. An answer, a landed change or the cleared cause is the event that wakes the roles. With no open epic nothing is started, the review of unmet goals included; what waits is shown in status. The harness's own detection of stops, waits and unhealthy services uses no model and runs as always. The operator's own conversation is never held.

A reviewer can check: a pass that ends at its turn limit having recorded a document for its events is followed after about ten minutes and leaves those events with the same role; a pass that recorded none is followed after an hour and counts toward moving them up.

### Where each step is recorded

Ruled on November 28, 2026, for yoyodyne-9k1y.15, from the reviewer's report on its first run and the question its developer raised. Step 3 was corrected the same day from the developer's proposal on that run. Today the code turns into events only the steps status names as owed, and six steps in the list above had no record status reads. An event is built only from a record, never from the words of an item or a note. Each event below is also a step status names as owed by its role, so what wakes a role is what status shows. The code that works out the steps status names, and the records of follow-ups, proposals and returned documents, were not read for this ruling; it rests on the reviewer's and the developer's account. A builder who finds a record below missing, or differing from what is said here, stops and asks the architect.

1. **A member too large for one change.** This is not a step of its own. A member whose change is too large to review as one change has its run stopped with that reason, and is a stopped member, which the development manager decides as any other, splitting it where that is her decision. An expected size written in an item's text is words, and wakes nobody.
2. **A follow-up of a member that fell due.** The record is a follow-up that names a member, whose due time has passed, and that is not settled. Each scheduler pass compares each such follow-up's due time with the time of the pass. That is the record's own time and not a pass started by the clock: with no follow-up due, no pass starts. It is settled when the follow-up is recorded as done or withdrawn. A follow-up that names no item names no member and wakes nobody while epic mode is on.
3. **A paid call or a start whose result cannot be known.** A start whose reservation points to a run record is that run, and a run whose result cannot be known is a stopped member, settled by the decision that settles any stopped run. A paid call held only in the epic's progress entry, which is a joining judgment, the check of the whole epic and the checks run for it, or the judgment of a review comment, is handled this way. When the lookup made before sending it again cannot find its result, the harness writes beside the reservation that its result is unknown. It then writes the identifier of a report beside it, and files that report addressed to the development manager, naming the epic, the member or check, and what the call was for. Her recorded handling of the report settles it. Once it is recorded, the harness makes the call once more under the same reservation, renewed: before anything is sent, it writes into the reservation that a second attempt is being made, and keeps in it the earlier unknown result and the identifier of the report about it. The callers find a call's result by its reservation's identifier, so the result of the second attempt is where they look, and one call keeps one record. A restart after the renewal looks the reservation up before sending again, as for any reservation. Where the second attempt's result cannot be known either, a report goes to the Lead Product Manager in the same way, and nothing more is sent until her handling is recorded. The harness reads nothing from either handling's words.
4. **A member with no description to build from.** The record is a member whose description and acceptance criteria are both empty as the tracker holds them, read on each scheduler pass. Only emptiness is read: whether a description is enough is not judged by code, and a developer who finds it too thin to build from stops the run, which is a stopped member. It is settled when either is no longer empty.
5. **A change proposed to a design a member needs.** The record is an undecided proposal against a document the architect owns, where a member needs that document. A member needs it where the member carries the needs-design label, or where the member's text names the document's path, found as the harness already finds which open items cite an unpublished document by its file. A path is matched as an identifier is; its meaning is not judged. It is settled when the proposal is decided. A proposal no member needs this way wakes nobody while epic mode is on, and is put to the architect's first pass after it ends.
6. **A document that answers a member and that a run handed back.** The record is a document write whose list of items it answers named a member when it was written, and whose publishing run handed it back. The record a returned run leaves keeps that list; where it does not today, building this keeps it. It is settled when the architect writes a new revision of the document or withdraws it. A returned document that answers no member wakes nobody while epic mode is on.
7. **How each is tested.** For each event in the list above, the test starts from the record that causes it, such as a stopped member's run, a due follow-up, an unknown reservation, an empty member, an undecided proposal or a returned document, and shows through the code that works out the steps status names that the right role's pass starts. A test that builds the wait by hand does not show this.
8. **A step only the operator can take, asked for by a role.** Ruled on December 6, 2026, from the developer's report on how status tells that a role asked the operator to run a command, filed while fixing status naming a role after it had answered (yoyodyne-hyax). Where a role's answer about an epic is that the operator run `yoyo epic add` or `yoyo epic remove`, the record is a report that role files addressed to no role, naming the epic, with the exact command it asks him to run in a field of its own, apart from the message. The harness checks that the field holds one of those two commands naming that epic, and refuses the report otherwise. Status reads the latest such report from that role about that epic and names the step as the operator's, showing the command, and no longer names that role as the one the epic waits on. It is settled when the operator runs the command the report names, when the same role files a newer such report about that epic, or when the Lead Product Manager records what became of the report. A reply that only quotes a command, with no such report, moves nothing to the operator. This uses the report record that already exists, so it adds no new kind of waiting record. Until it is built, the fix for yoyodyne-hyax recognises the command from the reply's wording; the change that builds this step removes that matching, and its test starts from a filed report as point 7 says.
9. **A member held for a role's conversation that waits on unfinished work.** Ruled on December 7, 2026, for finished parents being passed between the development manager and the Lead Product Manager every hour (yoyodyne-7v2f), read from main at 11b407ad. Today a member the tracker holds for a role's conversation is always that role's step (`internal/readmodel/epicstate.go`, where the hold becomes a wait owned by the role whose conversation it is). So a parent whose pieces are all written, and an item that waits on an open dependency, start a pass of that role every hour that finds nothing to do, move up after two, and end on status as a problem. From now on, such a member is first read the way a member held by a dependency is read: the pieces broken out of it, and the items it depends on through a blocking link, its own or those of an item it was broken out of. While any of those is unfinished, the member waits on that work, its wait is owned by nobody and names the work, and it is no role's event. Once all of it is finished: a member with at least one piece broken out of it is the Lead Product Manager's step, saying its pieces have all landed and it is hers to close, whichever role's conversation holds it, because she is the role that closes items; any other member goes back to the role whose conversation holds it, which still has its own work to do. The step is settled when the item closes, or when the role's own work on it is recorded. This reads the tracker's own links, which already say what the member waits on, so it adds no new kind of waiting record.

Rejected: reading an item's words to tell whether it is too large or which designs it needs, because the harness decides nothing by reading words; waking the architect for every undecided proposal while epic mode is on, because spend follows the work and a proposal no member needs loses nothing by waiting; sending an unknown paid call again with nobody told, because it may be paid twice; making that call again under a new reservation, as this subsection first said, because the callers find a call's result by its reservation's identifier and a new one would leave the result where none of them looks; leaving a step with no record to be found as a problem on status after a time, because nothing would have woken the role first; recognising an operator command by matching a reply's wording, because a reply that quotes a command it is not asking for would move the step to the operator by mistake; a new kind of record for an ask of the operator, because a report addressed to no role already reaches him and is already handled by the Lead Product Manager; closing a parent automatically when its last piece closes, because whether the pieces together met the parent's acceptance criteria is a judgment, and closing an item is the Lead Product Manager's act; pacing passes for a held member more slowly, because each pass would still find nothing anyone can move.

A reviewer can check: each of the six records above starts its role's pass and is named on status as that role's step; a member whose run stopped for being too large wakes the development manager as a stopped member; no follow-up due starts no pass; an unknown paid call files one report, is made once more after its handling under the same reservation, which keeps the earlier unknown result and its report, and a second unknown goes to the Lead Product Manager; a restart after the renewal sends nothing before looking the reservation up; a member with an empty description wakes the Lead Product Manager and one with any description does not; an undecided proposal against a document a member names by its path wakes the architect, and one against a document no member needs does not; a returned document that answers a member wakes the architect; a report carrying an epic add or remove command moves that epic's step to the operator with the command shown, a reply that only quotes the command moves nothing, and running the command settles the step; a member held for the development manager's conversation with two open pieces starts no pass over two hourly readings and is named on status as waiting on those pieces, and once the last piece closes it is one step for the Lead Product Manager; a member held for the architect's conversation that depends on an open item starts no pass until that item closes, and then wakes the architect; every event test begins from its record.

## What a woken role is sent: piece 14 (yoyodyne-9k1y.16)

A provider's cached context lapses soon after a turn, so a role woken rarely pays the full price for everything it is sent. Continuing a long conversation would then be the most expensive choice, and a turn sent only to keep the cache would be spending with no work in it. So an event's pass starts in a session of its own, as a recurring pass does now. It is given the role's instructions and memory, the account of the role's previous pass, the product intent whole, the epic's description, the event, the members it concerns, and the reports that are the event. It is not given the rest of the queue or the list of shipped documentation, which it can read by name. The saving is measured by the epic's cost record. No figure is claimed before that.

## Order

Piece 8 waits for piece 7. Pieces 9 and 12 follow 7 and 8 as their items say. Piece 10 waits for 8 and 9. Piece 11 waits for 9 and 10. Piece 13 waits for 8, 10 and 11, and piece 14 for 13.

## Rejected

- **Marking in the operator's record that progress has begun.** It would give the harness a way to write the record that only the operator's commands write.
- **No proof at all, reading a missing entry as empty.** A lost entry would let a paid call or a repair be made again without anyone being told.
- **Protecting against losing both files together.** It needs a third place for the same fact, which the same removal could also take. What is lost is listed under piece 7: limits and rounds start again, joined pieces fall out and calls may be repeated, and status shows the loss.
- **Progress kept for each epic and not each naming.** An epic named again would inherit joined pieces the operator did not see.
- **Ending and naming the epic again as the only way to take an item out.** The new naming lists only unfinished items, so the check of the whole would lose the finished members, the joined pieces and the rounds already made.
- **Taking an item out by writing the progress file.** The operator's word would then be in a file the harness writes.
- **Raising the limit of twelve by command.** Adding an item is already the operator's act, and a second command would authorize pieces nobody has seen.
- **The checking reviewer writing the correction.** The session that found a thing missing would then be setting the work that it judges.
- **A cancelled member counted as done by a role's word.** The operator named it, and an epic would be shown as delivered without something the operator asked for.
- **Asking the operator about every closed pull request or cancelled member.** Admitting the work again or replacing it is a role's decision.
- **Feedback on a delivered epic starting a pass while no epic is open.** With nothing named the operator has asked for nothing to run, and the feedback loses nothing by waiting where it is seen.
- **A cost limit that stops work under way.** It would leave paid work unfinished.

## How a reviewer checks it

- Piece 7: a test for each of the six rules on what shows an entry existed, including a stop between the two writes; status says progress is missing after both files are removed; a listing of every writer of each file; a test that a naming ended and made again has a new empty entry and the old one unchanged; a test that a join and an operator's add of the same item at once put it in one epic only; an item written into two open epics by hand does not start and both are named.
- Piece 8: records for every state, in the order in which they apply; one cancelled member or one open question is never shown as delivered; an epic with only a cancelled member left, or only a pull request closed unmerged, is Working and names the Lead Product Manager; adding a member after delivery opens the epic again.
- Piece 8, taking one item out: refused to a role's process, without words, and for an item not in the epic; a removed member and a removed joined piece no longer start, with the progress file unchanged; a removed item cannot join again and can be added; it can then be added to another epic; an epic whose only unfinished member was cancelled owes its check once that member is taken out; a record without removals is written byte for byte as before.
- Piece 9: a thirteenth piece does not join, and a removed piece still counts; an item the operator adds is not counted; the judging session wrote nothing it judges and gets the copied description and the removed items.
- Piece 10: each answer and what follows; only met and taken out together deliver; taken out with no removal to name is refused; an empty description is refused and no other is.
- Piece 11: the same comment read twice starts one judgment and at most one repair; one judged outside starts none; a piece to be rewritten is judged again; feedback on a delivered epic with none open starts nothing and is in status.
- Piece 12: past its limit an epic starts no member, and a run under way still lands; unknown cost is never nothing; a removed item's earlier cost stays.
- Piece 13: no pass starts by the clock; one test for each listed event shows the pass it starts; a critical report that names no member starts one pass; one that waits on a program manager starts the Lead Product Manager's and no program manager's; a day with every epic waiting and no such report starts none.
- Piece 14: the pass is sent what the list says and nothing else.
- Every piece: with no epic named, every existing test passes unchanged.
