---
id: what-is-built-and-what-is-wanted
kind: design
title: 'What is built and what is only wanted: the work recorded as building a document, a mark that stays right by itself, and a word on each agreed passage'
supports:
    - v1-goals
built: proposed
parent: design-document-upkeep
passages:
    - id: p0.1
      at: the-ruling/1
      words: One record says which documents an item builds.
      changed: 0
    - id: p0.2
      at: the-ruling/2
      words: A forgotten link is asked for when the
      changed: 0
    - id: p0.3
      at: the-ruling/3
      words: The mark a reader sees is worked out
      changed: 0
    - id: p0.4
      at: the-ruling/4
      words: When a mark may be wrong, the daily
      changed: 0
    - id: p0.5
      at: the-ruling/5
      words: What the pass is asked, and what it
      changed: 0
    - id: p0.6
      at: the-ruling/6
      words: The answer is recorded once, and the header
      changed: 0
    - id: p0.7
      at: the-ruling/7
      words: In epic mode the reading starts as a
      changed: 0
    - id: p0.8
      at: the-ruling/8
      words: On a document partly built, every agreed passage
      changed: 0
    - id: p0.9
      at: the-ruling/9
      words: The word is seen without choosing the passage.
      changed: 0
    - id: p0.10
      at: the-ruling/10
      words: What counts as belonging to a document. An
      changed: 0
    - id: p0.11
      at: the-ruling/11
      words: What is shown of a document's epics. Each
      changed: 0
    - id: p0.12
      at: the-ruling/12
      words: Being built now is shown while an item
      changed: 0
    - id: p0.13
      at: the-ruling/13
      words: Built work that is taken out. The check
      changed: 0
    - id: p0.14
      at: the-ruling/14
      words: A document that names no code. It gets
      changed: 0
    - id: p0.15
      at: the-ruling/15
      words: Work admitted before this. The items already open
      changed: 0
    - id: p0.16
      at: the-ruling/16
      words: The ruling on new waiting records. Nothing here
      changed: 0
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-30T18:18:55.705905Z
    reason: Third writing, answering the reviewer's two findings on the second. Which records count for a passage is now settled first, from the latest of its last change in meaning, the last check that found the document untrue, and the last reading, so an older judgment or older landed work never outranks a reading; piece 4 gains the test the reviewer asked for. A document found untrue stays at needs update, is read once before its writing turn, and sections 4 and 5 of design document upkeep are named for revision. Answers yoyodyne-igcme and yoyodyne-5a7lt. Read against main at 1ffa263dc.
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-30T18:18:55.705905Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 126, for document-126.1 under the automatic approval policy
---
# What is built and what is only wanted

Part of: overview > documents > design-document-upkeep

## What this is for

On December 30, 2026 the operator asked: "Are we doing a good enough job of distinguishing work that we want to be done from work that's already done and merged?" and "If there's an epic attached to a document, that too should be clearly called out." They want to open a document and know at once what is wanted, what exists, and which epic is doing something about it.

It serves the v1 goal that the approved document tree is the product's specification, and the goal of a traceable chain from the brief to the code. It is held to the standing goals of plain language and near autonomy: nobody has to remember to look, and nothing here asks the operator anything.

It answers two items: how a document's mark is put right, and what a reader sees of a document that is partly built (yoyodyne-igcme); and which work belongs to a document, so that its epic can be shown (yoyodyne-5a7lt). They are answered together because both rest on one record that is missing today. It sits under [design document upkeep](design-document-upkeep.md), which owns the mark and the daily pass that reads documents, and it is a document of its own because that design has little room left.

The mark is the `built` value in a document's header: proposed, partly built or built. The page shows it as Planned, Partly built or Built, under the document's title (yoyodyne-pilry).

## What exists today

Read on main at 1ffa263dc.

- The mark is set by the role that owns the document. The weekly header landing writes one only where a header has none (`internal/doccheck/headers.go`), so nothing corrects a wrong one. Four designs were reported marked proposed after all their pieces had landed.
- A work item that builds a piece of a design says so only in a sentence of its description, in whatever words its writer chose. Nothing the harness can read says which design it builds.
- A work item records each agreed passage it serves, as a line in its notes, through the `passages` field and the `serves` action of [delivery made real](delivery-made-real.md). Few documents have such a link.
- A document written to answer an item leaves its text in that item's notes. That says who asked for the document, not what builds it: the correction of one design's mark is noted on an item about four designs.
- The daily document pass can give a mark for a document that has none, on a line beginning `Built:` (`internal/cli/docupkeep.go`), and the record of document checks keeps it.
- The daily document pass skips a document that names no code, unless that document contradicts another (`internal/doccheck/upkeep.go`).
- A passage's evidence, the work serving it and what landed for that work are read afresh each time the page is opened. An owner's judgment that a passage holds keeps counting until the passage's wording changes, whatever happens to the code.

## The ruling

1. **One record says which documents an item builds.** It is a line in the work item's notes, `Builds document: <document> at revision <n>`, added by the harness and never rewritten. A later line, `No longer builds document: <document>`, ends it, and the newest line for a document decides. The tracker block's create action takes a new field, `builds`, a list of at most three document ids; the `serves` action takes the same field, and `builds_ended` to end a link. The roles are those that may name a passage: the Lead Product Manager, and the development manager for the pieces that role splits. Each document must be on main and of a kind that carries the mark. Text a role supplies that holds a line in this form is refused.
2. **A forgotten link is asked for when the item is created.** Where the title or description of a new item names, by its id or its path, a document marked proposed or partly built, and the action gives no `builds`, the creation is refused back naming that document. The role answers with the document, or with an empty list, which records the line `Builds no document`. Naming a document in passing is therefore never taken as building it, and never overlooked.
3. **The mark a reader sees is worked out from the last answer and what has happened since.** The last answer is the newer of two: the revision whose write stated `built`, and the newest answer the daily pass recorded. What has happened since is read from the items recorded as building the document:
   - the last answer was proposed and one of them has landed since: partly built;
   - the last answer was built and one of them, admitted since, is unfinished or has landed: partly built;
   - otherwise the mark is the last answer.

   So a built document given new work reads Partly built, and stays so after that work lands, until the code has been read again. Where the new work closed and nothing landed for it, the document reads Built again with no new reading: the code is as it was when that answer was given. No provider call is made for working out the mark, and nothing is stored. Every surface that shows the mark reads it from this one place.
4. **When a mark may be wrong, the daily pass reads the code and says.** A mark is in question in any of these cases:
   - at least one item recorded as building the document has landed since the last answer, whatever that answer was, and none of them is unfinished;
   - the daily check, or the check after a landing, finds the document untrue;
   - a revision that changes an agreed passage in more than wording lands on a document marked partly built or built;
   - the document is marked proposed or partly built and no reading under ruling 5 was ever recorded for it.

   Each case asks for one reading, and the answer ends it. A document found untrue stays at needs update, as section 4 of [design document upkeep](design-document-upkeep.md) says. In the other three cases a document not already at needs update is due as needs review, with the question about its mark as the reason, whether or not it names the code it covers. The first and third cases go ahead of every other document that needs review, and a document at needs update already goes first, so all three are answered within a day unless the weekly budget is spent, which status already says. The last case comes after every document due for another reason, as documents with no mark did, and is asked once.
5. **What the pass is asked, and what it answers.** It is one reading by the daily pass, on the document upkeep model, handed the document, the items recorded as building it with what landed for each, and the files it asks to read. It answers with the mark on a `Built:` line; for a document partly built, one sentence on a `Not built:` line saying in words what is missing; and a word, Built, Partly built or Planned, for each agreed passage, or that it cannot tell. It gives that word for every agreed passage, including those that landed work or evidence already seems to settle, because work that landed may since have been taken out. That the items have closed is a reason to ask, never the answer, because a design may name a piece nobody has admitted. Where it cannot tell the mark, the mark stays as it was and the document is left for its owner's next pass, with the reason; the same question is not asked again until something new puts the mark in question.
6. **The answer is recorded once, and the header follows.** The answer is a new kind of line in the record of document checks, naming the commit that was read, so it counts at once. The weekly header landing then writes the answer into the header, now also where the header holds another value.
7. **In epic mode the reading starts as a document check, and any writing turn comes after it.** Of the two kinds of start [documents in epic mode](documents-in-epic-mode.md) allows, a check and a writing turn, the reading is a check: it writes nothing to the document, so it may start for every document, inside the open epics or outside them, and its answer counts for both.
   - Where a check found the document untrue, the reading is made first and its answer is handed to the writing turn that follows. That is one reading for each such finding, and it does not settle the finding: only the writing turn, or a revision by the owner, does.
   - Where the reading itself finds that the text says something untrue about what is built, it records the document as needs update, with the reason, and never writes the revision itself. That finding does not put the mark in question again.
   - The writing turn starts only for a document inside the open epics while epic mode is on. Outside them the document waits at needs update, as that design says.
8. **On a document partly built, every agreed passage carries one of four words: Built, Partly built, Planned, or Not known yet.** Which records count is settled first. For each passage they are counted from the latest of three points: the revision that last changed the passage in more than wording; the commit at which a check last found the document untrue; and the commit the last reading of ruling 5 read. Nothing recorded for an earlier commit, or judged or observed before that point, counts toward the word. Of what is left, the first of these that applies decides:
   1. its evidence makes it verified, and every result that rests on was given after that point, or for that commit or a later one where it is a check: Built;
   2. work that serves it has landed after that point: Built where none of the work that serves it is unfinished, and Partly built where some is;
   3. that point is a reading, and the reading gave a word for the passage: that word;
   4. that point is not a reading, and the owner has stated the mark for the whole document in that revision or in one after that point: Built where they stated built, and Planned where they stated proposed and nothing recorded as building the document has landed since;
   5. otherwise: Not known yet.

   So a reading of the code outranks all evidence and all landed work from before it, a judgment that never expires by itself included, whether or not any check found the document untrue first. A passage whose built work was taken out stops reading Built when a check finds the document untrue or a reading finds the work gone, whichever is first. Beside the word the page says what it rests on: a check that passed, a judgment, work that landed, the owner's own statement, or the code as it was read on a date. Built is never shown as verified, which only evidence can say, and a passage whose evidence failed keeps saying so in the panel How it is checked and in Conflicts. How [verification made real](verification-made-real.md) works out whether a passage is verified does not change: older evidence still shows there, and only this word sets it aside.
9. **The word is seen without choosing the passage.** Each of the four has its own word and its own edge, so they are told apart without colour, and Planned never looks like Built. They are shown only on a document partly built, because on any other the label under the title already says it of every passage. That label's line gives the counts, such as `4 built, 2 planned, 1 not known yet`, and the sentence saying what is missing. A document with no agreed passages shows that sentence alone.
10. **What counts as belonging to a document.** An item belongs to a document when its notes say it builds the document, by ruling 1, or that it serves one of its agreed passages. Nothing else counts: not a mention, not the notes left by a document written to answer an item, and not the goal an item names, since a goals document would then belong to every epic. A document's epics are the epics that hold those items.
11. **What is shown of a document's epics.** Each epic is one line, with its title as a link, its state and its count of pieces landed, both exactly as the epics list gives them and from the same reading. The count is of the whole epic, not of the pieces for this document. An epic being worked on comes first, then one not started, then one delivered; past two, the rest are behind a count. A delivered epic stays shown, because it says how the document came to be built. Work in no epic adds no line, and a document with no recorded epic says nothing about one. Where the tracker could not be read, the line says so.
12. **Being built now** is shown while an item that belongs to the document is held by a run that has not ended, waiting in the merge queue included. An epic that has started some other piece does not count, because that says nothing about this document. A parked or stopped item does not count either.
13. **Built work that is taken out.** The check after a landing is told the document's mark, and that removing what the document says exists makes it untrue. The document is then at needs update, its mark is in question by ruling 4, and by ruling 8 nothing recorded earlier decides a passage's word any longer. Until the answer, the page shows the mark with the label it already has for a document found untrue, and a passage nothing newer settles reads Not known yet.
14. **A document that names no code.** It gets no check after a landing, so nothing notices at once when its built work is taken out. Asking such a document once which code it describes is ruled in [documents in epic mode](documents-in-epic-mode.md) and is not built; an open item carries it (yoyodyne-wk3ma.4). Until that lands, the line under the title of a document marked partly built or built that names no code says that later changes to the code are not checked against it. Its mark is still put in question by the other cases of ruling 4. No piece here waits for that item: once it lands, such a document gets its code named and is checked like any other, and the words on the page go by themselves.
15. **Work admitted before this.** The items already open that name such a document, and have no line of either kind, are listed by `yoyo document builds` and put in the Lead Product Manager's pass, at most 20 at a time, open epics first. That role settles each with `serves`. Closed items are not gone back over: the single reading in the last case of ruling 4 finds what they built.
16. **The ruling on new waiting records.** Nothing here adds a store or a schedule. A mark in question is a reason on the existing list of documents due. The list of ruling 15 is worked out from the items on each read, can only shrink once ruling 2 is on main, and belongs to the Lead Product Manager. None of the four lists in the design for fewer lifecycle states fits it, because nothing failed and nothing is held back by it.

## Build pieces, and their order

Sizes are changed lines, code and tests together. The first piece has to land first, and it is usable on its own by the roles that admit work. The second and third may follow it in either order. The fourth follows the third.

1. **Items say which document they build (about 450).** Rulings 1, 2 and 15: the line and its reading beside the passage lines in `internal/goal`, the `builds` and `builds_ended` fields with their description in the write instructions, the refusal, `yoyo document builds`, and the list in the Lead Product Manager's pass. Tests: a creation that names a planned design without `builds` is refused back, and accepted with an empty list; a link ended and named again counts; a role's own text holding the line is refused.
2. **A document's epics, and Being built now (about 350 to 550).** Rulings 10 to 12. This is the item already admitted (yoyodyne-5a7lt), whose own done list gives its tests. It needs piece 1.
3. **The mark stays right (about 600).** Rulings 3 to 7, 13 and 14, except the word for each passage: the mark worked out in one function that the page, the tree, the list of documents and its filters all read; the reasons a document is due and their order; the reading in the daily pass, started as a document check, and its recorded answer; the header landing writing a changed mark; and the line in the check after a landing. Tests, each over fixture records:
   - a planned design whose first piece lands reads partly built with no provider call;
   - one whose last piece lands is due that day, and reads built only after the answer;
   - one with a piece never admitted stays partly built after the answer;
   - a built design given a new piece reads partly built, still does after that piece lands, and reads built only after a new answer;
   - a built design whose new piece closes with nothing landed reads built again with no reading;
   - a document found untrue stays at needs update, is read once, and inside the open epics then gets its writing turn, handed the answer;
   - a document outside the open epics is read and its answer counts, and it gets no writing turn;
   - a reading that finds the text untrue does not make the document due for another reading.
4. **A word on each passage (about 550).** Rulings 8 and 9: the passage words in the reading and its record, working them out, the labels, the counts under the title, and the rows for them in [Dashboard styles](../parts/dashboard-styles.md) and the list of state words. Tests over fixture records:
   - a passage whose work landed, and whose document a check then finds untrue, stops reading Built at once, and reads Planned after a reading that says so, though the landed work is still recorded;
   - a passage an owner judged to hold, in a document no check found untrue, reads Planned once a reading alone finds its work gone;
   - a check that passes for a later commit than the reading, and leaves the passage verified on that result alone, brings Built back;
   - a passage changed in more than wording after it was built stops reading Built.

   Browser tests at both screen sizes: a built passage and a planned one side by side are told apart in black and white, and a passage with no record reads Not known yet.

Three designs hold as they read until these pieces land, and are revised then:

- When piece 3 lands: sections 4 and 5 of [design document upkeep](design-document-upkeep.md). Section 4 gains the question about a mark as a reason for needs review. In section 5, a document found untrue has its mark read before its writing turn, where today it goes straight to one, and the header landing also writes a mark that changed.
- When piece 3 lands: the section Checking every document of [documents in epic mode](documents-in-epic-mode.md), to name the reading among the checks.
- When piece 4 lands: section 7 of [the owner document page design](document-tree-as-the-specification.md). A passage not selected shows four marks today, and this word becomes the fifth.

## Restarts, and builds of different ages

Links are in the tracker's notes and answers in the record of document checks, both only ever added to. Marks, words, epics and counts are worked out on every read, so a restart loses nothing, and a reading cut off by one leaves the document due. The new kind of line in the record of document checks has a version of its own, as the owner's judgments have, so a build from before it skips the line. No header gains a field.

## What a reviewer can check

- No document whose recorded pieces have all landed goes more than a day without having been read against the code, unless the weekly budget is spent.
- No mark becomes Built because items closed, with one exception: a document already answered built, whose newer work closed with nothing landed, goes back to that answer.
- On a document partly built, no agreed passage is without a word, and none reads Built without saying what that rests on.
- Once a check finds a document untrue, or a reading has been made of it, no passage reads Built on the strength of anything recorded before that.
- With epic mode on, a reading starts for a document outside the open epics and no writing turn does.
- An epic is shown on a document only where a line in an item's notes ties them.

## What was considered and not chosen

- **Matching an item to its design by its wording.** It is how the four marks were found, and it cannot tell building a design from mentioning it.
- **Listing the pieces in the document's header.** The items do not exist when a design is written, so every admission would need a second revision of the document.
- **Marking a document built as soon as its last item closes.** It is wrong for every design with a piece nobody has admitted yet, and the mistake would then read as a fact.
- **Letting landed work or evidence decide a passage's word whatever was read later.** Work that landed stays recorded after its code is taken out, and a judgment stays until the wording changes, so the passage would read Built for ever.
- **Making the writing turn first for a document found untrue, and the reading after it.** The turn would write what is built without having been told, and the reading would then often ask for a second revision.
- **Putting every mark in question to the document's owner.** It spends the architect's pass on a question the daily pass already has a budget and a record for.
- **Landing each corrected mark by itself.** It would add a document landing for most design pieces, and epic mode would refuse some of them. The recorded answer is shown at once and the header catches up within the week.
- **Asking a role to mark passages by hand.** The records settle some passages and the daily pass reads the rest.
- **Showing Not known yet for everything the records do not settle, and stopping there.** Most passages have no recorded work today, so a built passage and a planned one would look the same, which is what the operator asked to end.
- **A line on the epic naming its document.** An epic's work may serve several documents, and its items already say which.
