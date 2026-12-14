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
    - internal/readmodel/epicdocuments.go
checked_at: 0d4284a5716d8de8b8125ecb22de64d5340c0006
built: partly built
parent: epic-mode
status: active
revision: 38
changed:
    action: amended
    by: architect
    at: 2026-12-14T12:11:09.818429Z
    reason: 'yoyodyne-j14nj: rules how a closed member whose work landed under another item counts as done. The rule is a tie the harness checks and records when the member is closed, never the close wording. This declines amendment-a5974c6d. The section is otherwise unchanged.'
approved:
    policy: approvals.designs
    revision: 38
    by: harness
    at: 2026-12-14T12:11:09.818429Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6014, for document-6014.1 under the automatic approval policy
---
# Epic mode, second part

Part of: overview > epic-mode

Epic mode (yoyodyne-9k1y) lets the operator name the epics the factory works on, and starts nothing outside them. The first part of the design, [Epic mode, first part](epic-mode-first-part.md), covers naming an epic, the one decision asked before anything starts, and what status says is held out. This part covers the rest: what the harness remembers about an epic, how an epic ends, what it costs, and when each role runs. What may join an epic is in [the joining design](epic-mode-joining.md), and how an epic is checked whole and what happens to review comments are in [the design for checking the whole epic](epic-mode-whole-check.md); the headings for them are kept here as pointers. It serves the autonomy goal, because the operator's one act of naming is enough to see an epic through, and the goal that spend follows the work.

The pieces are numbered from 7, after the six pieces of the first part. Pieces 7 to 14 are built. Some rulings added since, each dated where it is stated, may not be built yet, which is why this design is marked partly built.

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

Ruled on November 26, 2026, for yoyodyne-9k1y.22, and widened on December 5, 2026, for the fix to epic status for ruling and design members (yoyodyne-ifd.428.240). Narrowed for the fix that stops a revision finishing a member (yoyodyne-o95i): only a document's first landing counts. Widened again on December 12, 2026, for the miscount of members carried in a role's conversation (yoyodyne-0qni): for those, a revision counts too. Widened again on December 14, 2026, for members whose work landed under another item (yoyodyne-j14nj): a tie the harness checked and recorded counts, and the close wording still does not. Only the two delivered states and cancelled finish an epic. A member is done in one of three ways, read from the records each time.

1. **Its change is on the target branch,** however it got there: through the merge queue, merged on the forge outside the queue, or merged by hand. What shows it is a commit the harness recorded for that member, contained in the target branch at the commit the read model reads: the approved head of the member's run, or the merge commit of its pull request as the harness recorded it when it confirmed the merge. The forge reporting a merge is not enough on its own, and neither is a commit on the branch that no record ties to the member. A member whose pull request the harness has not yet confirmed as merged is shown as waiting for that confirmation, not as closed without a change. The read model asks the forge nothing itself.

   **A member whose work is a design or a ruling has a document as its change,** and it is done this way when the write that first brought a document answering it to the target branch has landed. What ties the two is the run that published that write. The harness records in that run, from the moment the document was written, each item the document answers: the items its owner named as answered, and the item its revision reason names by its first word. It also records the commit the document landed as. The run counts for the member where it names the member as answered and its landing commit, or another commit the harness recorded for it, is contained in the target branch at the commit the read model reads, by the same test as a member's own run. A document can also land with no run of its own: the harness found it already on the target branch, or the operator recorded it as landed by hand. Then the owning conversation's record of that landing, which names the document write and the commit, ties it to the items that write answers. Where the documents are kept in a companion intent repository the read model cannot read, the recorded landing stands, because the harness read the file at that commit when it recorded it. Status names the document and the commit, for example: done, its ruling, document blocked-list-groups, landed on main as commit 9b1967f8.

   **Only the first landing counts, for a member no conversation carries.** A revision of a document already on the target branch finishes no such member, whatever it names, and neither does a retire. The architect revises documents often, and while epic mode is on every revision has to name an open member to be published at all, so a revision naming a member is not evidence that the member's work is done. The first landing is read this way:

   - For a run in this repository, Git is asked for the commit that first added the document's file in the history of the commit the run landed: the oldest such commit that is not a merge, because a merge only carries in what its other side wrote. That commit has to be the run's own. It is not, and the run finishes nothing, where it is in the history of the commit the run started from, of the base its review was given, or of the target branch as the run found it when it landed. A run that recorded none of those three counts only where that commit is one the run recorded. A run whose write was a copy of another document, or a retire, finishes nothing.
   - For a run in the companion intent repository, which the read model cannot read, the harness's record of the write decides: it counts where the write was confirmed as creating the document with no copy of it there before.
   - For a document landed with no run, the conversation's record of the write decides the same way: it counts where the write was drafted as creating the document, with no copy of it there and not copied from another.
   - A reading that cannot ask Git counts a document run of this repository as finishing nothing, because it cannot tell a first landing from a revision. A Git question that fails makes the reading fail and say so; it is never read as a yes.

   **A member carried in a role's conversation is finished by any landed write of that role that answers it.** Such a member is one whose executor, recorded in the tracker when the item was admitted, names a role's conversation (`conversation:architect`, `conversation:product-manager` and so on), so the harness never selects it for a developer run. Its work can only ever be documents that role writes, and a revision, a placement or a retire is often the whole of it: moving a header to the short form, placing a document in the tree, checking a large design against the code. Such a member is done this way when a write answering it has landed, by the same tests of answering and landing as above, where:

   - the write's owner is the role the executor names: for a run, the owner its publication record holds; for a document landed with no run, the role of the conversation whose record holds the landing. An executor written before markers named a role, the bare `conversation`, accepts a write of any management role;
   - the write may create, revise, place or retire the document. The first-landing test is not applied to it.

   The executor is the record that separates this from the error the first-landing rule exists to stop. That error is a revision of the architect's naming an open item only so it could be published, and so counting a developer's member done whose code never landed. A developer's member names no conversation as its executor, so it stays under the first-landing rule. A conversation-carried member is the writing role's own work, set by the Lead Product Manager when she admitted it, not by the role that writes or closes it, and naming it on a revision says which of the role's own open items that revision serves. What is left is a role that closes its own item before the write that does its work has landed, while another of its writes naming the item has. That is accepted: the role closing its own work is the judgment that the work is done, and the reviewer of each document run has read what the write says it answers.

   A member whose ruling can only be written as a revision of an existing design, and which no conversation carries, is therefore not finished by that revision. The architect also records the ruling as a new decision record answering the member, which finishes it when it lands; otherwise the member is put to the Lead Product Manager as any closed member without a landed change is.

   **A member whose work landed under another item is finished by a tie the harness checked and recorded.** An example is the split of the guide on waiting (yoyodyne-9f8d.43). Its work reached main as commit 4c7ef195 on December 12, 2026, under the split of the guide on waiting out a provider or a network (yoyodyne-y7r2), and the Lead Product Manager closed it saying so. Nothing the harness wrote tied the two, so the epic counted the member as closed without a landed change. The tie is made this way:

   - **Who writes it.** The role closing the item, through the close action's optional `delivered_by`, which names one work item. The close action already needs the right to admit work, so the roles that may close may tie, and no other role can.
   - **What the harness checks first.** All of the following are checked, and where any fails the action is refused with the reason, and nothing is closed or recorded. The named item exists, and it is not the member itself. It is closed. It is done by its own landed change under this first way, and that change is contained in the target branch as the harness reads it at that moment. That change is either a commit its own runs recorded, or a landed write answering it. An item done only by a tie of its own, only by its children, or only by an approved run with no change is refused, so ties never chain. The member is in an epic the operator has not ended. A tie matters nowhere else, so for any other item the field is refused and the item can be closed plainly.
   - **What it writes.** The package that keeps the progress record keeps, in that record's files and beside the entries for each naming, a list of ties found by the member. Each tie holds: the member; the item that delivered it; the commit or document landing the check found; the role, conversation and turn that wrote it; when; and the reason given. It is written under the progress lock, whole, as the rest of the record is. It is not kept inside one naming's entry, so ending and naming an epic again keeps it. The tie is written first and the tracker close second. A stop between the two leaves a tie on an open item, which counts for nothing, because only a closed member is judged by a tie. The next close writes the same tie again.
   - **An item already closed.** The close action with `delivered_by` on an item already closed records the tie and closes nothing. This is how a member closed before this piece is mended, such as the split of the guide on waiting. A second tie for the same member replaces the first, and the record keeps the first as history.
   - **What the read model does.** A closed member is done this way when its tie names an item whose own landed change, by the tests of this first way, is contained in the target branch at the commit the read model reads. That is checked again at every reading, not taken from the check made when the tie was written. A tie whose item's change is no longer found there counts for nothing. The member is then named as closed without a landed change, with the tie beside it. Status says, for example: done, delivered by yoyodyne-y7r2, landed on main as commit 4c7ef195.
   - **Who checks the judgment.** That another item's change did this member's work is the closing role's judgment. The harness cannot check it, and the check of the whole epic does. The harness gives that check each tie (the member, the item that delivered it, its landed change and the reason given) as the member's change. A finding there becomes a correcting piece, as any other does.
   - **Losing it.** Losing both progress files loses the ties with everything else, as described under what shows that an entry once existed. Each tied member is then named as closed without a landed change again, and repeating the close action with `delivered_by` mends it.

   This needs no ruling under [the rule on new records of waiting work](../decisions/invariants/new-waiting-records-need-a-ruling.md). It holds no waiting work, only a finished judgment, and it is written by the package that already writes the progress record, in that record's own way.

   Only answering counts, and a tie counts as above. A document that names only the epic, or lists the member only as code it covers, does not finish the member. Neither does a write not yet landed, and nothing is read from a document's text or an item's close reason. A closed member whose only document is written and not landed is put to the Lead Product Manager as any closed member without a landed change is, and status names the waiting document beside it, so she can see it is on its way.
2. **Its item is judged by its summary and the reviewer approved it.** Nothing in the tracker marks such an item. It is read from the item's run: the run ended complete, the reviewer approved it as that item's work, and it recorded no change and no pull request.

   **A member whose whole work is a check that changes no file is done this way and no other.** Ruled on December 6, 2026, for the bug that counted such a member as closed without a landed change (yoyodyne-nmcq). An example is the dashboard epic's piece that records a passing browser check on main (yoyodyne-9515.5): its run changed nothing and the harness recorded the browser suite passing 98 of 98. Such a member is done when its run ended complete with no change and the reviewer approved it, having been shown every environment test result the harness recorded for that run on the commit under review. A passing check is not a fourth way to be done. Checks passing says the commands passed, not that the item asked for nothing more, and only the reviewer judges that. A run the reviewer escalated does not count, even where a role later closed the item on that run's record, because nothing is read from a close reason.

   Where the reviewer was not shown a result the harness had recorded, the fault is in the reviewer's evidence and is mended there: the evidence for a run with no change shows each environment test result recorded on the commit the review is of, which for an empty change is the commit the run started from. Until it is mended, such a member is put to the Lead Product Manager as closed without a landed change, as any is. She admits it again, and the next run, approved, finishes it. A run that changes nothing costs a few minutes, and the operator is not asked.
3. **It is closed and every child it holds is done.** A member with child items in the tracker counts as done where it is closed, holds at least one child, and every child counts as done by these same three ways, at any depth. The children are not members because of this. They start nothing, join nothing, do not count toward the twelve, and membership is still never worked out from parent links: this rule says only when a member's own work is finished, never what may start. The check of the whole epic is given each child's landed change as part of that member's.

A member closed with none of these is not done, and status names it, with any child that is not done, as closed without a landed change. A member still open whose child is open is not done either. That child is outside the members and does not start, so status names it as the wait, as for a prerequisite outside the members, and the operator may add it.

An item the operator took out is no longer a member and is not waited for. A member cancelled or given up by a role, or with an unanswered question, leaves the epic open and is named. It is never shown as delivered.

**What the read model does.** Checked against main at commit a51e6fd9 on December 13, 2026. The fix for ruling and design members (yoyodyne-ifd.428.240) is built. The run index keeps, for each document run, the items it answers, and its format moved on so the index was rebuilt from every run record; documents that landed before the fix, such as the ruling on grouping the Blocked list (yoyodyne-sg5o), are found that way. The run store lists the document runs that answer one item. Epic status (internal/readmodel/epicstate.go and internal/readmodel/epicdocuments.go) counts a closed member finished by its own runs first, then through those document runs, then through the conversations' records of documents landed with no run, and names the document and the commit that counted it. The fix that stops a revision finishing a member (yoyodyne-o95i) is built too: the read model asks the repository's Git which commit first added a document's file and whether one commit is in another's history (FirstAdded and CommitDescendsFrom in internal/gitworktree/firstadded.go), and firstLanding in internal/readmodel/epicdocuments.go applies the test above. A member whose work is only a check needs nothing new in the read model: approvedSummary in internal/readmodel/epicstate.go already counts its approved run.

**Counting members carried in a conversation** (yoyodyne-0qni) is built, and landed on December 12, 2026. carriedWriter in internal/readmodel/epicdocuments.go takes the member's executor, as the status reading already holds it from the item, and the owner of the write. Where the executor names a role's conversation, a document run counts without firstLanding when its publication record's owner is that role, and a landing with no run counts without its creating mark when the conversation whose record holds it is that role's; the bare `conversation` executor accepts any management role. Every other member goes through firstLanding as before. The commit that counted carries a mark saying the write was a revision (Revision on EpicLandedCommit in internal/readmodel/epicstate.go), and status then says "its revision of document" where it would otherwise say "its document".

A reviewer of a later change here checks that these still hold: a conversation-carried member closed before its revision landed, and one closed after, each count done; one whose answering revision is written and not landed is still named for the Lead Product Manager; one whose only landed write answering it is another role's does not count; a developer's member named by a landed revision of the architect's still does not count; and the bare `conversation` executor accepts any management role. Whether each of the eleven members the item named now counts in its epic's status was not checked when this was written. One that does not, because no landed write of its role names it, is reported to the Lead Product Manager by name rather than counted another way.

It needed no ruling under [the rule on new records of waiting work](../decisions/invariants/new-waiting-records-need-a-ruling.md): it reads records that already exist, the item's executor and the owner already on each document run, and writes none.

Rejected for counting members carried in a conversation: a label or field a role sets on the item to say which revision finished it, because that is a record a role writes and can get wrong, where the executor is set by the Lead Product Manager at admission and the owner of each write by the harness; marking each write as the one a member asked for, for the same reason and because nothing would check the mark; dropping the first-landing rule for every member, because that brings back the error it was made for on developer members; and asking the Lead Product Manager to take the eleven out of their epics, because a removal records them as not delivered, and their work did land.

**The tie for a member delivered under another item** (yoyodyne-j14nj) is not built at commit ead5a317. One build piece, sized at about 400 to 600 changed lines with its tests:

- the close action's `delivered_by` field and the checks above, in the conversation's tracker actions (internal/chat/tracker.go), refused for any action but close;
- the list of ties in the progress record's files (internal/epicprogress), with a function that gives the ties for a member as a reading;
- epic status counting a tied member after its own runs and documents and before its children, and the status line naming the item and the commit (internal/readmodel);
- the check of the whole epic given each tie as the member's change (internal/epiccheck);
- the epic-mode guide saying how a role closes a member whose work landed elsewhere;
- tests: a member tied to an item whose change landed counts done; one tied to an item whose change never reached the target branch is refused at close and, where the tie was written and the change later left the branch, counts for nothing; one with no tie is named as now; a tie to an item done only by a tie is refused; the close action with `delivered_by` on an already closed member records the tie and closes nothing; and a tie written before the close, with the close not made, counts for nothing. make test passes.

The change kept from the first build (pull request 4735) read the close reason, so it is not reviewed again as it stands. Its reading of the named item's own runs and documents (internal/readmodel/epicdeliveredby.go) may be kept, with its source changed from the close reason to the tie. Once the piece lands, the Lead Product Manager closes the split of the guide on waiting (yoyodyne-9f8d.43) again with `delivered_by` naming the split of the guide on waiting out a provider or a network (yoyodyne-y7r2), and the documents epic then counts it done with no other change.

Rejected for the tie: reading the close reason as a pointer to the item that delivered the member (amendment-a5974c6d), because words such as 'superseded by' or 'depends on' would finish a member, and nothing checks the named item's landing when the words are written. Keeping the tie inside one naming's entry, because ending and naming an epic again would lose it and name the member again. A new kind of tracker dependency, because the tracker client here knows only the parent and blocking kinds and the roles' link action writes blocking ones, so a new kind would need the tracker's support, which was not checked. Reading the item that delivered it from that item's own run, because a developer run records only its own item. Asking that run's reviewer, because that run is over before anyone knows another member needed it.

For the last of the ways a landing is found, status today reads every conversation's event log, once per status reading and only when some closed member is not counted done another way. The reader passes over lines of other kinds without decoding them, but it still reads every byte, and the busiest logs are tens of megabytes while the dashboard reads status often. The answer is right; the cost is the problem. The piece below replaces it, and it is not built yet: at a51e6fd9 the conversation record in internal/runstate/conversation.go keeps no list of landings.

**Keeping the documents landed with no run,** one follow-up piece after yoyodyne-ifd.428.240, sized at about 250 to 400 changed lines with its tests:

- Each conversation's record (internal/runstate/conversation.go) gains a list of the documents that conversation recorded as landed with no run of its own. Each entry holds the write, the document, the branch, the commit, when it was recorded, whether the write was drafted as creating the document with no copy of it there and not copied from another, and the items the write answers: the items its owner named as answered, the item its revision reason names by its first word, the items its publication record answers, and the items tied to it since. At most ten items per entry, as a write may answer at most ten. The record keeps the latest 64 entries. A member whose landing has fallen off that list is put to the Lead Product Manager as now.
- The conversation's session adds the entry where it records the landing today (settleLanded and MarkLanded in internal/chat/documentlanded.go), and the entry is saved in the same save that marks the write decided. It is the record's own writer through its own way of saving, so there is no second writer. If the process stops after the landing event is written and before that save, the write is still undecided when the session next opens, the landing is found again, and the entry is added then.
- A record written before this piece has no list and no mark saying it was filled. The session that opens such a record reads its own conversation's log once for the landings, drafts and ties the reader uses today, fills the list, sets the mark, and saves. Nothing else fills it.
- Epic status reads the list from the conversation records it already reads for waiting documents, and reads no event log to find a landing. A conversation whose record has not been filled yet contributes no landings until it next opens; a member that needed one stays named for the Lead Product Manager until then.
- Tests cover: a landing recorded by the harness and one recorded by the operator, each found by status from the record alone; a landing whose write revised an existing document, not counted for a member no conversation carries; a record written before this piece filled once from its log and not read again; the list kept to its latest 64; and status making no event log read for a member that is not done. make test passes.

This needs no ruling under [the rule on new records of waiting work](../decisions/invariants/new-waiting-records-need-a-ruling.md): it is a field added to an existing record, written only through that record's existing way of saving, and it holds no waiting work, only what already landed.

Rejected for the follow-up: keeping the log reading, because its cost grows with every log and falls on every status reading; a separate file of landings, because it would be a new record with a writer of its own beside each conversation's; a cache inside the reading process, because each process starts cold and the dashboard, the command line and the roles read status in different processes; and reading the landings from the documents' text on the branch, because only an answering record the harness wrote may finish a member.

A builder who finds that a conversation's record of a document landed with no run does not keep what the write answered stops and asks the architect, rather than reading it from the document's text.

**The fix for members whose work is only a check** (yoyodyne-nmcq) is built, in the reviewer's evidence rather than in epic status. The account of environment results given to the reviewer (describeEnvironmentEvidence in internal/orchestrator/environmenttests.go) shows the results recorded on the commit under review, which SubmittedHead in internal/runstate/environment.go gives as the run's submitted head or, for a run with no change, the commit it started from. A reviewer of a later change here checks that a run with no change and a passing environment test still shows that result, that an approved such run counts its member done in epic status, that one the reviewer escalated does not, and that a member closed with no run, change or document is still named.

Rejected for members whose work is only a check: counting any run with passing checks and no change, because that finishes work nobody reviewed and the brief says nothing lands unreviewed; counting a run the reviewer escalated once a role closes the item on its record, because that reads the close reason or needs a mark a role sets; and a new record of such work, because the run already records everything needed and the rule on new records of waiting work would apply.

Rejected for the fix itself: a fourth way to be done, because a document is a ruling member's change and one test for a change on the branch is easier to check than two; reading the close reason or the document's text, because anyone who writes either could then finish a member; requiring a run of the member's own, because work done in a role's conversation never has one; and a mark a role sets on the item when it closes it with nothing checked, because that is a second record a role writes and can get wrong, where the harness already records what a document answers. The tie for a member delivered under another item is not such a mark: the harness checks the landing before writing it and at every reading, and the check of the whole epic reviews it.

Rejected for the first-landing rule (yoyodyne-o95i): counting any revision that names the member, because every revision in epic mode must name an open member to be published, so the name says nothing about the member's work; counting the latest landing, for the same reason; and asking a role to mark which revision finishes a member, because that is a record a role writes and can get wrong, where Git and the harness's record of each write already say which write created the document. That rule stands for every member no conversation carries.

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

Once every member is done, status names the check of the whole epic as owed or under way.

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

This piece moved on December 7, 2026 to [Epic mode: checking the whole epic, and review comments after it](epic-mode-whole-check.md), word for word, under the same heading. The headings below are kept because code comments cite them; each points to the same heading there.

### Check results for the commit it reads

Moved to the subsection of the same name in [the design for checking the whole epic](epic-mode-whole-check.md).

#### An environment's test, such as the browser test

Moved to the subsection of the same name in [the design for checking the whole epic](epic-mode-whole-check.md).

### How a correcting piece names the check it came from

Moved to the subsection of the same name in [the design for checking the whole epic](epic-mode-whole-check.md).

### What records the answer on scope

Moved to the subsection of the same name in [the design for checking the whole epic](epic-mode-whole-check.md).

### What a reviewer checks in piece 10

Moved to the subsection of the same name in [the design for checking the whole epic](epic-mode-whole-check.md). The list for piece 10 at the end of this document still applies beside it.

## Review comments and questions about scope: piece 11 (yoyodyne-9k1y.13)

Piece 11 moved on December 7, 2026 to [Epic mode: checking the whole epic, and review comments after it](epic-mode-whole-check.md), word for word, under the same heading. That design is where its rules are stated and changed: how a change request on a member's pull request is judged, what becomes of feedback after a member closed or after the epic was delivered, and who answers a question about scope. The headings below are kept because code comments cite them; each points to the same heading there.

### Which pull requests are read, and for how long

Moved to the subsection of the same name in [the design for checking the whole epic](epic-mode-whole-check.md).

### A change request while the epic is handed over

Moved to the subsection of the same name in [the design for checking the whole epic](epic-mode-whole-check.md).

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
