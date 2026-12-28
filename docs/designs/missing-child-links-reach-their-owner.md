---
id: missing-child-links-reach-their-owner
kind: design
title: 'A parent''s missing child links reach its owner: named when the parent is written, and owed as a follow-up a day after the child lands'
supports:
    - v1-goals
built: partly built
parent: document-tree-for-every-project
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-28T06:39:41.990616Z
    reason: 'yoyodyne-r4mva: rules, from the developer''s report on piece 2, that a revision let through epic mode for its child links takes a waiting place like any other document. Carries two approved changes now that piece 1 (yoyodyne-ea4pg) is on main at 8b26efe2: the design is partly built, and each follow-up records the branch and commit its link was found missing at. Decision 5 now says what a later start does.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-28T06:39:41.990616Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7486, for document-7486.1 under the automatic approval policy
---
# A parent's missing child links reach its owner

Part of: overview > documents > document-tree-for-every-project

## What this is for

Every parent document links down to each of its children with one line saying what the child covers. [The document tree design](document-tree-for-every-project.md), decision 4, keeps that rule reported and never failed, because a new document and its parent's line land separately. It leaves fixing the gap to the parent's owner reading `yoyo document tree` at the start of a pass. That has not worked. By December 27, 2026, 20 parents were missing links to 32 children, and the architect had to fix them by hand as a separate work item, adding the missing links (yoyodyne-kdknb). Two things failed:

- revising a parent did not tell its owner which children it still did not link to, so revisions went out without the line;
- a missing link nobody fixed became nobody's work, and while epic mode was on no pass started for it at all. Even if a pass had started, epic mode would have refused the parent's revision for naming no open epic.

The Lead Product Manager asked for this design on December 27, 2026 at 14:19 PST, for the item on missing child links that never reach their owner (yoyodyne-r4mva), which the operator put in the epic on the document tree as the product's specification (yoyodyne-k6p43) at 14:18 PST.

It serves the goal of a traceable chain from the brief through goals, designs and work, because a reader walks down the tree by those links, and the goal that the approved document tree is the product's specification, because an owner follows a passage's dependencies on the document page. It must not break the autonomy goal: nothing here reaches the operator, and the parent's owner adds the line without asking anyone.

## What is built

Piece 1, the follow-up for a missing link (yoyodyne-ea4pg), is on main, read at commit 8b26efe2 on December 27, 2026. Its code is `internal/orchestrator/childlinks.go`, which writes the follow-ups, and `internal/followup/checkrun/childlinked.go`, which runs the check. Piece 2 (yoyodyne-dhzv8) and piece 3 (yoyodyne-9p55j) are each their own work item, and neither was on main at that commit.

## What it rests on

Read on main at commit 5d637338 on December 27, 2026, before anything here was built:

- `internal/doctree/doctree.go`: the rule that a parent links to each child, `Tree.WithDocument`, and `Report.Failing`, which leaves that rule out;
- `internal/readmodel/documenttree.go`: the document page already shows the problem on both documents and names the parent's owner as the one who fixes it;
- `internal/chat/waitingdocuments.go`: `answerWrite`, the sentence a role is given when its document write is recorded;
- `internal/chat/epicdocuments.go`: the refusal of a document outside the open epics, and `ForPersonsCommand`, the one existing case it lets through;
- `internal/orchestrator/designlandingwake.go`: the wake that starts the Lead Product Manager's pass for a landed design, which runs whether or not epic mode is on;
- `internal/followup/check.go` and [the follow-ups design](follow-ups.md): the closed list of checks and what is built of it.

Not read: the code that brings a follow-up back to its owner after its first deadline. Each build piece reads the code it changes first, and stops and asks the architect where that code does something this design does not account for.

## Decisions

### 1. Writing a parent names the children it does not link to, and refuses nothing

When a role writes a document, by creating or revising it, the harness reads the tree on the target branch with the written document in place of its landed copy (`Tree.WithDocument`). It then finds every child of that document that the written text does not link to. Where there are any, the sentence saying the write is recorded gains one more sentence, of this form:

> It does not link to 2 of its children: Work finished in a role's own conversation (finished-conversation-work, at docs/designs/finished-conversation-work.md), and A second child (its id, at its path). The write is not refused for this; add a line for each, saying what it covers, in this revision or your next one.

Where the written document is a child whose parent does not link to it, the sentence names the parent and says that its owner will be asked once the child lands, as decision 2 says. The write is never refused, because decision 4 of the document tree design still holds: a child and its parent's line land separately.

A write the harness cannot judge, because the tree could not be read, says so in the same place and refuses nothing.

Rejected: refusing a parent's revision that leaves a child out. A revision often has a different reason, such as a correction elsewhere in the document, and refusing it would hold that correction up over a line the owner may still be writing. Rejected: telling the owner only at landing. By then the reasoning is gone, and the line costs a whole extra revision and run.

### 2. A missing link is a follow-up owned by the parent's owner

A missing link is something owed, so it is recorded as a [follow-up](follow-ups.md), the one record of waiting work. That meets the rule in [the invariant on new records of waiting work](../decisions/invariants/new-waiting-records-need-a-ruling.md): this design adds one entry to the closed list of checks in the follow-ups design, and no new record, queue or schedule.

- **The check.** A new check on the closed list, `child-linked`, takes two arguments, `parent` and `child`, both document ids. It passes when, on the target branch at its current commit, the parent's text links to the child's file. It also passes when the child no longer names that parent, or is no longer in the tree because it was retired, since then nothing is owed. It reads the document tree from Git and calls no model.
- **Where the link was found missing.** Each follow-up records the target branch and the commit the link was found missing at. The check reads that branch in the main checkout, and judges nothing until the branch there holds that commit. A checkout that has not caught up with a landing lacks the child only because it is behind, and without this the check would take the child for retired and close the follow-up.
- **Who owns it.** The role that owns the parent's kind of document: the architect for a design, decision, part description, guide or the overview, and the Lead Product Manager for the brief and the goals documents. That role is the owner because only the owner chooses the words of the line, which is why the document tree design rejected the harness writing it.
- **Who waits.** The harness, with its origin recorded as the harness. It blocks no item and holds no intake, so its deadlines are those for priority 2 and lower: back to its owner after 24 hours, and to the owner's manager after 72 hours.
- **When it is written.** Whenever a document run lands on the target branch, the harness reads the tree at the landed commit. For each missing link that has no open follow-up, it writes one as it records the landing. Reading the whole tree, and not only the landed document, also catches a link dropped by a parent's revision and a gap left by a change landed by hand. One follow-up is open per parent and child, never two. What could not be written never fails the landing: it is noted on the document's work item, and the next landing reads the whole tree again.
- **When it ends.** Its check passes, which the check runner finds on its ordinary interval, or its owner closes it with a reason, as any follow-up ends. Where the owner closed it and the link is still missing, the next document landing writes another.

Rejected: a timer or record of its own for how long a link has been missing. That would be a second store of waiting work, which the invariant refuses without a reason none of the four lists can serve, and the follow-up list serves this. Rejected: dating the gap from the child's last commit in Git. A child revised every day would never fall due.

### 3. A link follow-up past its first deadline starts its owner's pass, in epic mode too

Once a `child-linked` follow-up passes its first deadline, a day after the child landed, it starts its owner's recurring pass the way the wake for landed designs starts the Lead Product Manager's (`designlandingwake.go`). That is a firing of the owner's own recurring task, taken through the path epic mode lets start, carrying the task's prompt. The message lists each parent with its missing children: each child's title, id and path, and how long the link has been missing, in the operator's local time. It also says that the revision is let through epic mode as decision 4 says.

One firing covers every link follow-up of that owner that is past its deadline, at most 20 parents, with the rest left for the next firing. After a pass that completed, the next firing for the same follow-ups is taken no sooner than 24 hours later, so an owner who cannot fix one that day is not woken for it every hour. A pass that did not complete leaves them due, and the next firing waits at least the recurring minimum after the last one, as the wake for landed designs does. Past the second deadline, the follow-up goes to the owner's manager as the follow-ups design says, by its own piece 4. This design adds nothing to that.

Only this check wakes a pass in epic mode. Whether every late follow-up should do so is a wider question for [the epic mode design](epic-mode-design.md), and it is not ruled here. This one is ruled because the work it asks for is one line per child in one document, and decision 4 lets that through.

Rejected: admitting a work item per missing link. Each item would be outside the open epic, so it would sit unstarted until the operator added it to the epic himself, which is the routing to him the autonomy goal forbids. It would also cost a developer run for a line only the document's owner may write.

### 4. Epic mode lets through a revision that only adds the missing links

While epic mode is on, a revision naming no open epic or member is refused when it is written ([documents in epic mode](documents-in-epic-mode.md)). A revision of a parent is let through, and its publishing run is not held for the open epics, when both of these hold:

- the parent has an open `child-linked` follow-up that the writing role owns;
- compared line by line with the parent's copy on the target branch, the revision only adds lines, and every added line that is not blank holds a link to a child named by one of those open follow-ups.

The harness checks both in code when the write arrives, the same way `ForPersonsCommand` marks a person's own command. A revision that also changes anything else is judged as every write is, so this cannot carry other changes past the epic, and its refusal says what else it does. The reviewer of the landing run is told that the revision was let through for its child links. It sees the same comparison and refuses a change that is more than that.

What the harness writes itself, the header and the "Part of" line under the title, is not part of the comparison. The header fields a role does set, such as the title, the parent and the code covered, have to stay as they are.

**It takes a waiting place like any other document.** Decided December 27, 2026, from the developer's report on building piece 2 (yoyodyne-dhzv8). Each role has eight places for waiting documents ([conversations](../parts/conversations.md), rule 6). A document that waits only because epic mode will not publish it holds one against every new document except one that answers an item of an open epic. A revision let through for its child links gets no such exception. Where all eight places are taken, it is kept and sent once one frees, with nothing to write again. That is rare: a document outside the open epics is refused when it is written, so the only ones left waiting on epic mode are those confirmed before it began, or whose item or epic has since left the open ones. Their writer can tie each to an open epic or withdraw it.

Rejected: sending it ahead of the documents that wait only on epic mode. That would be a second exception in how the places are counted, to hurry a line whose absence is reported and stops nothing. Rejected: letting through any revision of a parent that has a missing link. A role could then put an unrelated change past the epic by also adding one line.

### 5. Links missing today

At the first start of the build that holds piece 1, the harness reads the tree once and writes a follow-up for each missing link, dated at that start. So none falls due sooner than a day after the build is running, and the link clean-up already under way (yoyodyne-kdknb) has that day to finish. One that it has not fixed by then wakes its owner the way decision 3 says, and nothing needs mending by hand.

Every later start reads the tree the same way, and writes a follow-up only for a missing link that never had one. That catches a gap no document landing saw, and does not bring back one its owner closed with a reason.

## Which constraints are safety boundaries

None of these is a safety boundary. The missing link is still reported and never failed, which keeps the boundary that one landing carries one owner's one file. The exception in decision 4 is enforced in code so that epic mode keeps meaning what the operator set it to mean. It is a guard on the epic's focus, not on safety.

## Who owns it, restarts, and what anyone can see

The follow-up is the record, so a restart loses nothing: the check runner and the wake read the open follow-ups again. The parent's owner owns each one. While one is open, `yoyo status`, the dashboard and the owner's passes show it the way they show every follow-up, and the document page goes on showing the missing link on both documents. Once the line lands, the check passes on the runner's next interval and the follow-up closes, with the time recorded.

Cost to throughput: one tree read per document landing and one per round of checks while a link follow-up is open, with no model calls; and one extra owner pass a day at most while links are owed. The revisions it asks for are one-line changes that run the document checks once each.

## Build pieces

In this order, because pieces 2 and 3 read the follow-ups piece 1 writes. Sizes are changed lines with tests, against this project's range of 300 to 600.

1. **The follow-up for a missing link (about 500 lines). Built, by yoyodyne-ea4pg.** In `internal/followup`, the `child-linked` check and its two arguments on the closed list, and its run in the check runner. In `internal/doctree`, a call returning the missing links at one commit. At each document run's landing, a follow-up is written for each missing link that has none, owned by the parent's owner. The first-start pass of decision 5 is included. Tests: a child landing under a parent that does not link to it writes one follow-up owned by that parent's owner; landing it again writes no second one; the parent's line landing passes the check; a retired child passes it.
2. **Naming missing children when a parent is written, and the epic-mode exception (about 450 lines): yoyodyne-dhzv8.** In `internal/chat`, the sentence of decision 1 in the answer to a write, and the exception of decision 4, with the reviewer told why the revision was let through. Tests: a revision leaving a child out is recorded with the sentence and not refused; in epic mode a revision only adding a link to a child with an open follow-up is let through; one adding that line and changing another is refused.
3. **The wake (about 400 lines): yoyodyne-9p55j.** In `internal/orchestrator`, beside `designlandingwake.go`, a link follow-up past its first deadline starts its owner's recurring pass, in epic mode and out, with the message of decision 3, the 24-hour spacing after a completed pass, and the bound of 20 parents. Tests: the wake fires a day after the follow-up is written and not before; it fires with epic mode on; it does not fire again within 24 hours of a completed pass; an owner of the brief is woken as the Lead Product Manager.

Piece 1 can land alone and changes nothing anyone sees until a link is a day overdue. Piece 2 can go before piece 3; piece 3 needs piece 1.

## What a reviewer can check

- A revision of a parent that leaves out a child is recorded, not refused, and its answer names the child by title, id and path.
- A document landing under a parent that does not link to it writes exactly one follow-up, owned by the parent's owner, with the `child-linked` check, and none when the parent already links to it.
- The follow-up closes once the parent's line is on the target branch, and also once the child is retired or moved to another parent. It stays open while the branch in the main checkout does not hold the commit the link was found missing at.
- A day after landing, with epic mode on, the parent's owner's pass starts and lists the missing children.
- In epic mode, a revision that only adds those links lands without naming an epic; one that adds a link and changes anything else is refused.
- Such a revision written while its role's eight waiting places are taken is kept, and sent once one frees.
- Nothing in this design names the operator, admits a work item, or fails a landing.
