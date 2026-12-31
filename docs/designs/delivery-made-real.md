---
id: delivery-made-real
kind: design
title: 'Delivery made real: links between an agreed passage and the work carrying it out, in both directions, and the delivery panel on real records'
supports:
    - v1-goals
built: built
parent: document-tree-as-the-specification
passages:
    - id: p1.1
      at: the-ruling/1
      words: Two sides, each written by the role that
      changed: 1
    - id: p1.2
      at: the-ruling/2
      words: Naming a passage when work is admitted. The
      changed: 1
    - id: p1.3
      at: the-ruling/3
      words: Naming a passage on work already admitted. A
      changed: 5
    - id: p1.4
      at: the-ruling/4
      words: Goals are linked already. For a passage that
      changed: 1
    - id: p1.5
      at: the-ruling/5
      words: Epics are worked out from their members. An
      changed: 1
    - id: p1.6
      at: the-ruling/6
      words: Landed changes. For each item linked to a
      changed: 1
    - id: p1.7
      at: the-ruling/7
      words: The refusal piece 7 asked for. Naming a
      changed: 1
    - id: p1.8
      at: the-ruling/8
      words: The two sides agree, checked where the document
      changed: 1
    - id: p1.9
      at: the-ruling/9
      words: Work based on an older revision. An open
      changed: 1
    - id: p1.10
      at: the-ruling/10
      words: A removed passage. An item that names a
      changed: 1
    - id: p1.11
      at: the-ruling/11
      words: Records written before this lands. Items without a
      changed: 1
    - id: p1.12
      at: the-ruling/12
      words: Bounded. An item keeps at most 10 passage
      changed: 1
    - id: p1.13
      at: the-ruling/13
      words: The ruling on waiting records. A flag of
      changed: 1
settled:
    - revision: 1
      passage: p1.3
      outcome: new-work
      names: yoyodyne-p47q7
    - revision: 1
      passage: p1.9
      outcome: new-work
      names: yoyodyne-p47q7
    - revision: 1
      passage: p1.10
      outcome: new-work
      names: yoyodyne-p47q7
    - revision: 1
      passage: p1.12
      outcome: new-work
      names: yoyodyne-p47q7
    - revision: 1
      passage: p1.13
      outcome: new-work
      names: yoyodyne-p47q7
evidence:
    - name: naming passages when work is created
      passage: p1.2
      kind: check
      names: test
      test: TestACreationRecordsThePassagesItsWorkServes
    - name: what is refused when a passage is named
      passage: p1.2
      kind: check
      names: test
      test: TestAPassageThatCannotBeLinkedIsRefused
    - name: which roles may name a passage
      passage: p1.2
      kind: check
      names: test
      test: TestOnlyTheTwoRolesThatDecomposeNameAPassage
    - name: serves adds one line and changes nothing else
      passage: p1.3
      kind: check
      names: test
      test: TestServesAddsTheLineAndChangesNothingElse
    - name: serves records that a passage is no longer served
      passage: p1.3
      kind: check
      names: test
      test: TestServesRecordsThatAnItemNoLongerServesAPassage
    - name: which roles may use serves
      passage: p1.3
      kind: check
      names: test
      test: TestOnlyTheTwoRolesThatDecomposeNameAPassage
    - name: what landed for each item
      passage: p1.6
      kind: check
      names: test
      test: TestLandedChangesComeFromTheQueueAndThenFromMergeCommits
    - name: a question to the owner holds back new links
      passage: p1.7
      kind: check
      names: test
      test: TestAPassageWhoseChangeWaitsOnTheOwnerIsNotNamed
    - name: an outcome and its item agree
      passage: p1.8
      kind: check
      names: test
      test: TestAnOutcomeNamingWorkThatServesOtherPassagesIsRefused
    - name: work on an older revision is flagged until it is settled
      passage: p1.9
      kind: check
      names: test
      test: TestWorkOnAnOlderRevisionIsFlaggedUntilRecordedAgainOrClosed
    - name: ending a link ends the flag for an older revision
      passage: p1.9
      kind: check
      names: test
      test: TestAnEndedLinkEndsItsFlagWhileTheItemStaysOpen
    - name: work naming a removed passage is flagged
      passage: p1.10
      kind: check
      names: test
      test: TestWorkNamingARemovedPassageIsFlaggedWithTheRevisionThatRemovedIt
    - name: ending a link ends the flag for a removed passage
      passage: p1.10
      kind: check
      names: test
      test: TestAnEndedLinkEndsItsFlagWhileTheItemStaysOpen
    - name: only the ten newest passages count
      passage: p1.12
      kind: check
      names: test
      test: TestAnItemServesTheTenPassagesNamedMostRecently
    - name: an ended passage takes no place
      passage: p1.12
      kind: check
      names: test
      test: TestAnEndedPassageIsNotServedUntilNamedAgain
    - name: at most 100 items are listed and the rest counted
      passage: p1.12
      kind: check
      names: test
      test: TestADeliverySaysWhatItLeftOutAndWhatItCouldNotRead
    - name: the limit on the search for a removed passage
      passage: p1.12
      kind: judgment
      names: findRemoved in internal/readmodel/passagedelivery.go reads at most MaxOutcomeCommits changes, the limit of 100 that internal/readmodel/documentoutcomes.go sets for the outcome panel. No test goes past that limit for a removed passage.
    - name: a flag ends when its link is ended
      passage: p1.13
      kind: check
      names: test
      test: TestAnEndedLinkEndsItsFlagWhileTheItemStaysOpen
    - name: nothing stores a flag or schedules a check on it
      passage: p1.13
      kind: judgment
      names: flagged and findRemoved in internal/readmodel/passagedelivery.go work the flags out from the items and the document on each read. Look for anything that stores a flag, or that schedules another look at one.
status: active
revision: 5
changed:
    action: amended
    by: architect
    at: 2026-12-31T01:20:23.611086Z
    reason: 'Carries the approved change amendment-c3e36ea00643641ad8a74d27196e8af2: serves also records which documents an item builds and no longer builds, so it takes four lists and needs at least one of them. Ruling 3 and the part on ending a link say so, as the design what-is-built-and-what-is-wanted asks when its first piece lands. Nothing about passages changes.'
    outcomes:
        - passage: p1.3
          outcome: existing-work
          names: yoyodyne-mz9ah
    impact:
        passages:
            - passage: p1.3
              answers:
                - item: yoyodyne-mz9ah
                  why: That work builds the two added lists, so the passage states what it does and asks nothing more of it.
                - item: yoyodyne-5a7lt
                  why: It shows a document's epics from the lines this action adds. The passage now says the action adds them, which is what that work needs, and nothing it relies on is removed.
                - item: yoyodyne-hczrn
                  why: It corrects what documents say is built. This revision keeps this one true and changes nothing that work rests on.
                - item: yoyodyne-k6p43
                  why: The epic keeps every link between a passage and its work as it was. The action gains two lists about documents, and naming or ending a passage works as before.
        follows:
            - 'Nothing further has to be built: the change for yoyodyne-mz9ah already takes the four lists and refuses an action that gives none of them.'
approved:
    policy: approvals.designs
    revision: 5
    by: harness
    at: 2026-12-31T01:20:23.611086Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 229, for document-229.1 under the automatic approval policy
---
Part of: overview > dashboard > document-tree-as-the-specification

## What this is for

This is the child design for piece 8 of [the owner document page design](document-tree-as-the-specification.md), delivery made real in both directions. Section 7 of that design asks that an owner can follow a changed passage to its epics, open work, landed changes and checks, and follow an epic back to the passage and revision that justified it. Section 9 asks for work based on an older revision to be flagged, and for the delivery panel to show real records. This design says where each link is kept, who writes it, what the harness checks, and how the page reads it. It is part of the epic Owners work from the document tree as the product specification (yoyodyne-k6p43), and is the design the owner page child designs item (yoyodyne-fx0ry) owed for piece 8.

It serves the v1 goal that the approved document tree is the product's specification, in the words "see each passage's dependencies, and the epics and work implementing a change to it, and follow them back", and the goal of a traceable chain from the brief through goals, designs, work, code changes and verification. It is held to the standing goals of plain language and near autonomy: no link is asked of the owner, and every link is named in words.

It was written on December 27, 2026, and how a link ends was added on December 28, 2026. All three of its build pieces are on main. What exists today, how the page reads it, and the build pieces were last revised on December 29, 2026, read against main at 745ca96b2. The four lists `serves` takes were added on December 30, 2026, read in the change of yoyodyne-mz9ah that builds two of them.

## What exists today

- A work item records the goal it serves as one line in its notes, added and never rewritten, read back with the newest line winning (`Note`, `NoteFor` and `NamedIn` in `internal/goal/goal.go`). A goal that carries an identifier is recorded by it.
- A work item records each agreed passage it serves, and each it no longer serves, as a line in its notes (`internal/goal/passages.go`). Only the harness writes these lines, for the `passages` field on a creation and for the `serves` action, once it has checked them (`internal/chat/passageserving.go`).
- A work item records which documents it builds, or that it builds none, as lines beside those (`internal/goal/builds.go`). [What is built and what is only wanted](what-is-built-and-what-is-wanted.md#the-ruling) rules on them.
- A goal is an agreed passage: it sits under a goals document's `Goals` heading, which [passage identity](passage-identity.md) counts as agreed. Like any agreed passage, it gets an identity the first time its document is revised after identities began to be written, and is known by its address until then.
- [What became of each edit](edit-outcomes.md) records each changed agreed passage's outcome in the revision's entry in the header. The words `existing-work` and `new-work` name a work item, and `new-work` must name one created after the edit.
- [Impact before work](impact-before-work.md) puts a revision whose impact account carries a question to the owner on his approval. Naming a passage on work is refused while such a question waits, as section 7 below says.
- An epic is a tracker item whose members are its children, and its membership changes only by the operator's `yoyo epic add` and `yoyo epic remove`.
- The merge queue keeps a record of each landing, naming the work item and the merge commit, and the merge commit's first line names the item.
- The delivery panel, and the list in Conflicts of work based on an older revision or naming a removed passage, are drawn from these records each time they are opened (`internal/readmodel/passagedelivery.go`). Neither has example data.

## The ruling

1. **Two sides, each written by the role that already owns it, and nothing stored twice.** The document's side is the outcome entries the owning role writes (piece 6): they say which work carries out a change. The work's side is a line in the work item's notes, written when the work is admitted: it says which passage the work serves and at which revision. Each is the record of its own writer. The panel shows both, and says beside each link which side recorded it.
2. **Naming a passage when work is admitted.** The tracker block's create action takes a new optional field, `passages`, a list of at most 10 entries, each naming a document by its id and an agreed passage by its identity. The harness checks each against the document's header on main and writes one line per passage on the new item, `Serves passage: <document> <identity> at revision <n>`, where `n` is the document's revision on main at admission. The line is written through the same path as the goal line, so notes stay append-only. The roles that admit work are the ones that may name a passage: the Lead Product Manager and, for the pieces she splits, the development manager.
3. **Naming a passage on work already admitted.** A new tracker action, `serves`, open to the same roles, adds the same line to an existing item, at the document's current revision. It is how an older item gains a link, and how a flag of section 9 is cleared. The same action can also record that the item no longer serves a passage, as [Ending a link](#ending-a-link) says, and which documents the item builds or no longer builds, as [What is built and what is only wanted](what-is-built-and-what-is-wanted.md#the-ruling) says. It takes four lists and needs at least one of them. It changes nothing else on the item.
4. **Goals are linked already.** For a passage that is a goal, every item whose goal line resolves to that goal serves it. The panel shows those items under the heading of work attributed to this goal, and says that the revision they were admitted against was not recorded. No item is rewritten to add a passage line for a goal it already names.
5. **Epics are worked out from their members.** An epic serves the passages its members serve, each with the revision its member recorded. From an epic, the panel leads to each of those passages at that revision. Nothing is written on an epic, because its membership is the operator's own.
6. **Landed changes.** For each item linked to a passage, the panel lists what landed for it, from the merge queue's record of each landing. Where a landing predates that record, it is read from the first line of the merge commits on main, at most the newest 1,000, with how many were not read said.
7. **The refusal piece 7 asked for.** Naming a passage, at creation or with `serves`, is refused while a change to that passage waits on the owner's answer: a waiting revision or an undecided proposal of the document whose impact account carries a question, and which changes that passage. The refusal names the document and passage in words, quotes the question, and says that the work can be admitted once the owner has answered. It applies only to a named passage, never to a goal line, so work under a goal is not held up by a question about another change to it.
8. **The two sides agree, checked where the document side is written.** When a role writes an outcome of `existing-work` or `new-work` naming an item, the write is refused back, naming the item, if the item's newest passage lines name other passages of this document but not this one. An item that names no passage of this document is accepted, and the panel shows the link as recorded by the document only. Since piece 7 keeps a revision carrying a question from being confirmed before the owner answers, and section 7 here refuses its work until then, the work for a change the owner must answer can only start after his answer.
9. **Work based on an older revision.** An open item is flagged when its newest line for a passage names a revision older than the revision that last changed the passage's words, the passage's `changed` in the header. The flag says, in words, which revision the work was admitted against and which revision changed the passage since, and names the role that admitted the work as the one to move it next. It shows in the delivery panel and in the Conflicts view, under work based on an older revision. It ends when that role records the passage again with `serves`, which says the work still holds against the new wording, when that role records that the work no longer serves the passage, or when the item closes. It is worked out on every read and kept nowhere.
10. **A removed passage.** An item that names a passage the document no longer has is shown as serving a removed passage, naming the revision that removed it where the history read finds it. It is shown in Conflicts in the same way as section 9, for the same role. It ends when that role records that the item no longer serves the passage, or when the item closes.
11. **Records written before this lands.** Items without a passage line are not flagged and are not counted as unlinked. The panel shows them only where an outcome entry or their goal line links them.
12. **Bounded.** An item keeps at most 10 passage lines that count, the newest for each passage, and a passage it no longer serves is not one of them. The panel lists at most 100 items per passage, with how many were left out said. The history read for removed passages uses the bound of 100 commits the outcome panel uses.
13. **The ruling on waiting records.** A flag of section 9 or 10 reminds a role of something it owes, so it needs the ruling the invariant on new waiting records asks for. It is not a new list: it is an entry in the Conflicts view, which the parent design already rules, and it is worked out from the item and the document each time it is read. Nothing schedules a check on it again, and it ends as sections 9 and 10 say.

## Ending a link

The role that admitted an item can record that it no longer serves a passage, so a flag for a removed or reworded passage can end while the work goes on.

- **The field.** Beside `passages`, `serves` takes `ended`, in the same shape and with the same limit of 10 entries. Its other two lists, `builds` and `builds_ended`, are about documents and not passages. An action gives at least one of the four, and an empty `builds` counts as given, because it says the item builds no document. The same passage is never in both `passages` and `ended`. The action's reason is required, and is kept in the item's notes.
- **The line.** Each entry of `ended` adds one line, `No longer serves passage: <document> <identity>`. For each passage the newest line of either kind decides, so a passage ended by mistake is named again with `passages`. Nothing earlier in the notes is changed.
- **What is checked.** An entry of `ended` is checked against the item's own lines and not against the document, because the document may no longer have the passage. One the item does not serve now is refused, naming the item and the passage. Section 7 does not refuse an ending: a question waiting on the owner holds back new links, not the removal of an old one. If any entry in any of the four lists is refused, nothing in the action is recorded.
- **Only the harness writes the line.** Text a role supplies that holds a line in this form is refused, as text holding a `Serves passage:` line is.
- **What the panel shows afterwards.** The item leaves the passage's work, and its flag ends. Where the document's own outcome entry still names the item, the panel keeps that link as recorded by the document, and says that the work item has since recorded that it no longer serves the passage. For the check of section 8, an ended passage is one the item does not name.

## How the page reads it

- **The delivery panel.** For the selected passage, served at `/api/documents/<id>/delivery`, to the token alone, as the document's text is served: its epics, each with the revision that justified it; its open work, each item named by its title and then its identifier, with its state, and with the flag of section 9 where it applies; what landed, with the date in local time and the zone named; and work that closed with no landed change found.
- **Whether the passage has been checked.** One line below those lists, the last in the panel, gives the passage's state in words, with a button that opens the verification panel, which says why. The state is worked out as [verification made real](verification-made-real.md) says, and this panel keeps no account of its own.
- **From an epic back.** The epic's entry leads to each passage it serves, opened at the revision named, using the history read the outcome panel uses.
- **Conflicts.** The section of work based on an older revision lists every flag of sections 9 and 10. Each opens its passage in place, except a removed passage, which is named in words because there is nothing left to open.
- **The list of what waits on the owner.** An entry whose work item names a passage links to that passage.
- **No example data.** The panel has no Example heading, and the tests of section 8 of the parent design keep passing.

## Build pieces, and the order they shipped in

Nothing here added a field to a header, a waiting write or a proposal, so no older running build could meet a field it refuses: the lines are in notes, which every build reads as text, and the action and its fields are parsed only by the build that offers them to roles.

- **8a. Links written and checked. Built** (yoyodyne-0w6b5). The `passages` field on create and the `serves` action, their description in the write instructions given to the roles that admit work, the note line, the refusal of section 7, the agreement check of section 8, and the bound of section 12, each with a test that the action or write is refused back naming the problem.
- **8b. The delivery panel on real records. Built** (yoyodyne-9am1y). The delivery address; goal and epic links worked out as sections 4 and 5 say; landed changes; the flags of sections 9 and 10 in the panel and in Conflicts; the link from the list of what waits on the owner; removing the example delivery data and its heading. Browser tests at both screen sizes: every item is named by its title before its identifier; every date is local with the zone named; a flag says both revisions and who moves it next; the panel carries no Example heading.
- **8c. Ending a link. Built** (yoyodyne-p47q7). The parts of [Ending a link](#ending-a-link) about passages: the `ended` list and its description in the write instructions, the line and its reading in `internal/goal/passages.go`, the refusals, and the panel's words where only the document still names the item. Tests: an ended link ends the flag of section 9 and of section 10 while the item stays open; a passage named again after an ending counts again; an ending is accepted for a passage the document no longer has; an entry the item does not serve is refused, naming it; an ended passage takes none of the 10 places.

The `builds` and `builds_ended` lists are not a piece of this design. They are piece 1 of [What is built and what is only wanted](what-is-built-and-what-is-wanted.md#build-pieces-and-their-order), built by yoyodyne-mz9ah.

## What must be true

- From any agreed passage, the owner can see the epics, open work and landed changes carrying it out, and from an epic get back to the passage and revision that justified it.
- Work for a change the owner must answer cannot be linked to its passage before he answers.
- Open work admitted against an older wording of its passage is shown as such, with who moves it next, until that role records it against the new wording or records that it no longer serves the passage.
- A flag on open work can always be ended by the role it names, without closing the work.
- The delivery panel shows only real records, says what is not yet known, and carries no Example heading.

## Restarts and ownership

The work's side is in the tracker's notes, written at admission or by `serves`. The document's side is in the document's header in Git. The epic links, landed changes and flags are worked out on each read and kept nowhere. A restart onto a new build loses none of them, and repeating a `serves` for the same passage at the same revision adds no new link.

## What was considered and not chosen

- **Only the document's side, with the item named nowhere.** Admission could not be refused for an unanswered question, because nothing at admission would say which passage the work is for.
- **Only the work's side.** Outcomes of `existing-work` and `new-work` would have to be copied onto items, and the parent design puts the outcome in the revision log.
- **The harness writing the passage line onto an item when an outcome names it.** It would have publication write to the tracker on another role's behalf, and two writers for one line.
- **Refusing work under a goal while any question about that goal waits.** It would hold up unrelated work for as long as one question waits, at a cost to throughput the autonomy goal does not allow, when the question is about one change.
- **A link field on the epic.** Its membership is the operator's own act, and the passages its members name already say what it serves.
- **Keeping a list of flags.** It would hold a fact the item and the document already settle between them, and drift from them.
- **Leaving the flag until the item closes.** It would name a role as the one to move it while giving that role nothing it could do.
- **Ending the flag as soon as the item names another passage.** An item may serve several passages, so naming one says nothing about another.