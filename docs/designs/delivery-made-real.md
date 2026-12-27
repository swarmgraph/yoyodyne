---
id: delivery-made-real
kind: design
title: 'Delivery made real: links between an agreed passage and the work carrying it out, in both directions, and the delivery panel on real records'
supports:
    - v1-goals
built: proposed
parent: document-tree-as-the-specification
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-27T16:00:49.875969Z
    reason: 'The child design piece 8 of the owner document page needs before it is admitted (yoyodyne-fx0ry). There are two sides to each link, each written by the role that already owns it: outcome entries in the document header, and a passage line in the work item''s notes written at admission or by a new serves action. Goals and epics are linked by working them out from what is already recorded. Admission naming a passage is refused while a question to the owner waits on a change to it, as piece 7 asked. Open work admitted against an older revision is flagged and cleared by recording the passage again. Rejected: one side only, publication writing to the tracker, refusing all work under a goal, a field on epics, and a stored list of flags.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-27T16:00:49.875969Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7345, for document-7345.1 under the automatic approval policy
---
Part of: overview > dashboard > document-tree-as-the-specification

## What this is for

This is the child design for piece 8 of [the owner document page design](document-tree-as-the-specification.md), delivery made real in both directions. Section 7 of that design asks that an owner can follow a changed passage to its epics, open work, landed changes and checks, and follow an epic back to the passage and revision that justified it. Section 9 asks for work based on an older revision to be flagged, and for the delivery panel to show real records. This design says where each link is kept, who writes it, what the harness checks, and how the page reads it. It is part of the epic Owners work from the document tree as the product specification (yoyodyne-k6p43), and is the design the owner page child designs item (yoyodyne-fx0ry) owes for piece 8.

It serves the v1 goal that the approved document tree is the product's specification, in the words "see each passage's dependencies, and the epics and work implementing a change to it, and follow them back", and the goal of a traceable chain from the brief through goals, designs, work, code changes and verification. It is held to the standing goals of plain language and near autonomy: no link is asked of the owner, and every link is named in words.

It was written against main at a818e486, read on December 27, 2026. The designs for piece 6, what became of each edit (`docs/designs/edit-outcomes.md`), and piece 7, impact before work (`docs/designs/impact-before-work.md`), were read from their pull requests, #6155 and #6157, which had not landed.

## What exists today

- A work item records the goal it serves as one line in its notes, added and never rewritten, read back with the newest line winning (`Note`, `NoteFor` and `NamedIn` in `internal/goal/goal.go`). A goal that carries an identifier is recorded by it.
- A goal is an agreed passage: it sits under a goals document's `Goals` heading, which [passage identity](passage-identity.md) counts as agreed, and from piece 5b it carries a passage identity in the document's header.
- The piece 6 design records each changed agreed passage's outcome in the revision's entry in the header. The words `existing-work` and `new-work` name a work item, and `new-work` must name one created after the edit.
- The piece 7 design puts a revision whose impact account carries a question to the owner on his approval, and asks this design to refuse admitting work linked to a passage while such a question waits.
- An epic is a tracker item whose members are its children, and its membership changes only by the operator's `yoyo epic add` and `yoyo epic remove`.
- The merge queue keeps a record of each landing, naming the work item and the merge commit, and the merge commit's first line names the item.
- The delivery panel is drawn from invented example data under `delivery` in `internal/dashboard/assets/document-examples.js`.

## The ruling

1. **Two sides, each written by the role that already owns it, and nothing stored twice.** The document's side is the outcome entries the owning role writes (piece 6): they say which work carries out a change. The work's side is a line in the work item's notes, written when the work is admitted: it says which passage the work serves and at which revision. Each is the record of its own writer. The panel shows both, and says beside each link which side recorded it.
2. **Naming a passage when work is admitted.** The tracker block's create action takes a new optional field, `passages`, a list of at most 10 entries, each naming a document by its id and an agreed passage by its identity. The harness checks each against the document's header on main and writes one line per passage on the new item, `Serves passage: <document> <identity> at revision <n>`, where `n` is the document's revision on main at admission. The line is written through the same path as the goal line, so notes stay append-only. The roles that admit work are the ones that may name a passage: the Lead Product Manager and, for the pieces she splits, the development manager.
3. **Naming a passage on work already admitted.** A new tracker action, `serves`, open to the same roles, adds the same line to an existing item, at the document's current revision. It is how an older item gains a link, and how a flag of section 6 is cleared. It changes nothing else on the item.
4. **Goals are linked already.** For a passage that is a goal, every item whose goal line resolves to that goal serves it. The panel shows those items under the heading of work attributed to this goal, and says that the revision they were admitted against was not recorded. No item is rewritten to add a passage line for a goal it already names.
5. **Epics are worked out from their members.** An epic serves the passages its members serve, each with the revision its member recorded. From an epic, the panel leads to each of those passages at that revision. Nothing is written on an epic, because its membership is the operator's own.
6. **Landed changes.** For each item linked to a passage, the panel lists what landed for it, from the merge queue's record of each landing. Where a landing predates that record, it is read from the first line of the merge commits on main, at most the newest 1,000, with how many were not read said.
7. **The refusal piece 7 asked for.** Naming a passage, at creation or with `serves`, is refused while a change to that passage waits on the owner's answer: a waiting revision or an undecided proposal of the document whose impact account carries a question, and which changes that passage. The refusal names the document and passage in words, quotes the question, and says that the work can be admitted once the owner has answered. It applies only to a named passage, never to a goal line, so work under a goal is not held up by a question about another change to it.
8. **The two sides agree, checked where the document side is written.** When a role writes an outcome of `existing-work` or `new-work` naming an item, the write is refused back, naming the item, if the item's newest passage lines name other passages of this document but not this one. An item that names no passage of this document is accepted, and the panel shows the link as recorded by the document only. Since piece 7 keeps a revision carrying a question from being confirmed before the owner answers, and section 7 here refuses its work until then, the work for a change the owner must answer can only start after his answer.
9. **Work based on an older revision.** An open item is flagged when its newest line for a passage names a revision older than the revision that last changed the passage's words, the passage's `changed` in the header. The flag says, in words, which revision the work was admitted against and which revision changed the passage since, and names the role that admitted the work as the one to move it next. It shows in the delivery panel and in the Conflicts view, under work based on an older revision. It ends when that role records the passage again with `serves`, which says the work still holds against the new wording, or when the item closes. It is worked out on every read and kept nowhere.
10. **A removed passage.** An item that names a passage the document no longer has is shown as serving a removed passage, naming the revision that removed it where the history read finds it. It is shown in Conflicts in the same way as section 9, for the same role.
11. **Records written before this lands.** Items without a passage line are not flagged and are not counted as unlinked. The panel shows them only where an outcome entry or their goal line links them.
12. **Bounded.** An item keeps at most 10 passage lines that count, the newest for each passage. The panel lists at most 100 items per passage, with how many were left out said. The history read for removed passages uses the bound of 100 commits the outcome panel uses.
13. **The ruling on waiting records.** A flag of section 9 or 10 reminds a role of something it owes, so it needs the ruling the invariant on new waiting records asks for. It is not a new list: it is an entry in the Conflicts view, which the parent design already rules, and it is worked out from the item and the document each time it is read. Nothing schedules a check on it again, and it ends as section 9 says.

## How the page reads it

- **The delivery panel on real records.** For the selected passage, served at `/api/documents/<id>/delivery`, to the token alone, as the document's text is served: its epics, each with the revision that justified it; its open work, each item named by its title and then its identifier, with its state, and with the flag of section 9 where it applies; what landed, with the date in local time and the zone named; and, until piece 9 records checks against passages, one line saying that no check is yet recorded against this passage.
- **From an epic back.** The epic's entry leads to each passage it serves, opened at the revision named, using the history read the outcome panel uses.
- **Conflicts.** The section of work based on an older revision lists every flag of sections 9 and 10, each opening its passage in place.
- **The list of what waits on the owner.** An entry whose work item names a passage now links to that passage, replacing the link to the work item that section 7 of the parent design allowed until this piece.
- **The example data goes.** In the same change, `delivery` leaves the example file and the panel loses its Example heading, and the tests of section 8 of the parent design keep passing.

## Build pieces, and the order they ship in

Nothing here adds a field to a header, a waiting write or a proposal, so no older running build meets a field it refuses: the new lines are in notes, which every build reads as text, and the new action and field are parsed only by the build that offers them to roles.

- **8a. Links written and checked.** The `passages` field on create and the `serves` action, their description in the write instructions given to the roles that admit work, the note line, the refusal of section 7, the agreement check of section 8, and the bound of section 12, each with a test that the action or write is refused back naming the problem. Follows piece 5b, piece 6a and piece 7b. About 450 changed lines.
- **8b. The delivery panel on real records.** The delivery address; goal and epic links worked out as sections 4 and 5 say; landed changes; the flags of sections 9 and 10 in the panel and in Conflicts; the link from the list of what waits on the owner; removing the example delivery data and its heading. Browser tests at both screen sizes: every item is named by its title before its identifier; every date is local with the zone named; a flag says both revisions and who moves it next; the panel carries no Example heading. Follows 8a and piece 6b. About 450 changed lines.

Both are inside the project's range and each is checked by its own tests.

## What must be true when it is done

- From any agreed passage, the owner can see the epics, open work and landed changes carrying it out, and from an epic get back to the passage and revision that justified it.
- Work for a change the owner must answer cannot be linked to its passage before he answers.
- Open work admitted against an older wording of its passage is shown as such, with who moves it next, until that role records it against the new wording.
- The delivery panel shows only real records, says what is not yet known, and carries no Example heading.

## Restarts and ownership

The work's side is in the tracker's notes, written once at admission or by `serves`. The document's side is in the document's header in Git. The epic links, landed changes and flags are worked out on each read and kept nowhere. A restart onto a new build loses none of them, and repeating a `serves` for the same passage at the same revision adds no new link.

## What was considered and not chosen

- **Only the document's side, with the item named nowhere.** Admission could not be refused for an unanswered question, because nothing at admission would say which passage the work is for.
- **Only the work's side.** Outcomes of `existing-work` and `new-work` would have to be copied onto items, and the parent design puts the outcome in the revision log.
- **The harness writing the passage line onto an item when an outcome names it.** It would have publication write to the tracker on another role's behalf, and two writers for one line.
- **Refusing work under a goal while any question about that goal waits.** It would hold up unrelated work for as long as one question waits, at a cost to throughput the autonomy goal does not allow, when the question is about one change.
- **A link field on the epic.** Its membership is the operator's own act, and the passages its members name already say what it serves.
- **Keeping a list of flags.** It would hold a fact the item and the document already settle between them, and drift from them.