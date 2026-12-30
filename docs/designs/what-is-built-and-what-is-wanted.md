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
      words: When a mark may have become built, the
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
      words: On a document partly built, every agreed passage
      changed: 0
    - id: p0.8
      at: the-ruling/8
      words: The word is seen without choosing the passage.
      changed: 0
    - id: p0.9
      at: the-ruling/9
      words: What counts as belonging to a document. An
      changed: 0
    - id: p0.10
      at: the-ruling/10
      words: What is shown of a document's epics. Each
      changed: 0
    - id: p0.11
      at: the-ruling/11
      words: Being built now is shown while an item
      changed: 0
    - id: p0.12
      at: the-ruling/12
      words: Built work that is taken out. The check
      changed: 0
    - id: p0.13
      at: the-ruling/13
      words: Work admitted before this. The items already open
      changed: 0
    - id: p0.14
      at: the-ruling/14
      words: The ruling on new waiting records. Nothing here
      changed: 0
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-30T18:04:55.085049Z
    reason: 'Rules how a document''s built mark stays right by itself and how a reader sees which passages of a partly built document exist (yoyodyne-igcme), and which work and epics belong to a document (yoyodyne-5a7lt). Both need one record that does not exist today: which document an item builds. Names four build pieces with sizes and order. Read against main at 1ffa263dc.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-30T18:04:55.085049Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 119, for document-119.1 under the automatic approval policy
---
# What is built and what is only wanted

Part of: overview > documents > design-document-upkeep

## What this is for

On December 30, 2026 the operator asked: "Are we doing a good enough job of distinguishing work that we want to be done from work that's already done and merged?" and "If there's an epic attached to a document, that too should be clearly called out." He wants to open a document and know at once what is wanted, what exists, and which epic is doing something about it.

It serves the v1 goal that the approved document tree is the product's specification, and the goal of a traceable chain from the brief to the code. It is held to the standing goals of plain language and near autonomy: nobody has to remember to look, and nothing here asks the operator anything.

It answers two items: how a document's mark is put right, and what a reader sees of a document that is partly built (yoyodyne-igcme); and which work belongs to a document, so that its epic can be shown (yoyodyne-5a7lt). They are answered together because both rest on one record that is missing today. It sits under [design document upkeep](design-document-upkeep.md), which owns the mark and the daily pass that reads documents, and it is a document of its own because that design has little room left.

The mark is the `built` value in a document's header: proposed, partly built or built. The page shows it as Planned, Partly built or Built, under the document's title (yoyodyne-pilry).

## What exists today

Read on main at 1ffa263dc.

- The mark is set by the role that owns the document. The weekly header landing writes one only where a header has none (`internal/doccheck/headers.go`), so nothing corrects a wrong one. Four designs were found marked proposed after all their pieces had landed.
- A work item that builds a piece of a design says so only in a sentence of its description, in whatever words its writer chose. Nothing the harness can read says which design it builds.
- A work item records each agreed passage it serves, as a line in its notes, through the `passages` field and the `serves` action of [delivery made real](delivery-made-real.md). Few documents have such a link.
- A document written to answer an item leaves its text in that item's notes. That says who asked for the document, not what builds it: the correction of one design's mark is noted on an item about four designs.
- The daily document pass can give a mark for a document that has none, on a line beginning `Built:` (`internal/cli/docupkeep.go`), and the record of document checks keeps it.
- A passage's evidence, the work serving it and what landed for that work are read afresh each time the page is opened.

## The ruling

1. **One record says which documents an item builds.** It is a line in the work item's notes, `Builds document: <document> at revision <n>`, added by the harness and never rewritten. A later line, `No longer builds document: <document>`, ends it, and the newest line for a document decides. The tracker block's create action takes a new field, `builds`, a list of at most three document ids; the `serves` action takes the same field, and `builds_ended` to end a link. The roles are those that may name a passage: the Lead Product Manager, and the development manager for the pieces she splits. Each document must be on main and of a kind that carries the mark. Text a role supplies that holds a line in this form is refused.
2. **A forgotten link is asked for when the item is created.** Where the title or description of a new item names, by its id or its path, a document marked proposed or partly built, and the action gives no `builds`, the creation is refused back naming that document. The role answers with the document, or with an empty list, which records the line `Builds no document`. Naming a document in passing is therefore never taken as building it, and never overlooked.
3. **The mark a reader sees is worked out from the last answer and what has happened since.** The last answer is the newer of two: the revision whose write stated `built`, and the newest answer the daily pass recorded. What has happened since is read from the items recorded as building the document:
   - the last answer was proposed and one of them has landed: partly built;
   - the last answer was built and one of them, admitted since, is not finished: partly built, until it closes;
   - otherwise the mark is the last answer.
   No provider call is made for this, and nothing is stored. Every surface that shows the mark reads it from this one place.
4. **When a mark may have become built, the daily pass reads the code and says.** A mark is in question when the document is not marked built, at least one item recorded as building it has landed since the last answer, and none of them is unfinished. It is also in question where the daily check, or the check after a landing, finds the document untrue; where a revision that changes an agreed passage in more than wording lands on a document marked built without stating the mark; and once for each document marked proposed or partly built for which no answer was ever recorded. A document whose mark is in question is due, as needs review. The first three kinds go ahead of every other document that needs review, so they are answered within a day unless the weekly budget is spent, which status already says; the last kind comes after every document due for another reason, as documents with no mark did.
5. **What the pass is asked, and what it answers.** It is one turn of the daily pass, on the document upkeep model, handed the document, the items recorded as building it with what landed for each, and the files it asks to read. It answers with the mark on a `Built:` line; for a document partly built, one sentence on a `Not built:` line saying in words what is missing; and a word for each agreed passage that ruling 7 leaves open. That the items have closed is a reason to ask, never the answer, because a design may name a piece nobody has admitted. Where it cannot tell, the mark stays as it was and the document is left for its owner's next pass, with the reason.
6. **The answer is recorded once, and the header follows.** The answer is a new kind of line in the record of document checks, so it counts at once, including for a document no open epic covers, because nothing is written to the document. The weekly header landing then writes the answer into the header, now also where the header holds another value. Where the text itself says something untrue about what is built, the pass writes a revision as it does for any untrue document, and the same rules about epic mode apply to that revision.
7. **On a document partly built, every agreed passage carries one of four words: Built, Partly built, Planned, or Not known yet.** The first of these that applies decides:
   1. its evidence makes it verified: Built;
   2. work that serves it has landed since its wording last changed: Built where none of that work is unfinished, and Partly built where some is;
   3. the daily pass gave a word for it since its wording last changed: that word;
   4. the last answer for the whole document, given since the passage's wording last changed, was built: Built. Where it was proposed and nothing recorded as building the document has landed since: Planned;
   5. otherwise: Not known yet.
   Beside the word the page says what it rests on: a check that passed, work that landed, or the code as it was read on a date. Built is never shown as verified, which only evidence can say, and a passage whose evidence failed keeps saying so in the panel How it is checked and in Conflicts.
8. **The word is seen without choosing the passage.** Each of the four has its own word and its own edge, so they are told apart without colour, and Planned never looks like Built. They are shown only on a document partly built, because on any other the label under the title already says it of every passage. That label's line gives the counts, such as `4 built, 2 planned, 1 not known yet`, and the sentence saying what is missing. A document with no agreed passages shows that sentence alone.
9. **What counts as belonging to a document.** An item belongs to a document when its notes say it builds the document, by ruling 1, or that it serves one of its agreed passages. Nothing else counts: not a mention, not the notes left by a document written to answer an item, and not the goal an item names, since a goals document would then belong to every epic. A document's epics are the epics that hold those items.
10. **What is shown of a document's epics.** Each epic is one line, with its title as a link, its state and its count of pieces landed, both exactly as the epics list gives them and from the same reading. The count is of the whole epic, not of the pieces for this document. An epic being worked on comes first, then one not started, then one delivered; past two, the rest are behind a count. A delivered epic stays shown, because it says how the document came to be built. Work in no epic adds no line, and a document with no recorded epic says nothing about one.
11. **Being built now** is shown while an item that belongs to the document is held by a run that has not ended, waiting in the merge queue included. An epic that has started some other piece does not count, because that says nothing about this document. A parked or stopped item does not count either.
12. **Built work that is taken out.** The check after a landing is told the document's mark, and that removing what the document says exists makes it untrue. It then becomes due, its mark is in question by ruling 4, and every word the daily pass gave before stops counting. Until the answer, the page shows the mark with the label it already has for a document found untrue. A document that covers no code gets no such check, so every document marked partly built or built has to name the code it covers; the daily pass already asks once which code a document describes ([documents in epic mode](documents-in-epic-mode.md)).
13. **Work admitted before this.** The items already open that name such a document, and have no line of either kind, are listed by `yoyo document builds` and put in the Lead Product Manager's pass, at most 20 at a time, open epics first. She settles each with `serves`. Closed items are not gone back over: the single reading of ruling 4 finds what they built.
14. **The ruling on new waiting records.** Nothing here adds a store or a schedule. A mark in question is a reason on the existing list of documents due. The list of ruling 13 is worked out from the items on each read, can only shrink once ruling 2 is on main, and belongs to the Lead Product Manager. None of the four lists in the design for fewer lifecycle states fits it, because nothing failed and nothing is held back by it.

## Build pieces, and their order

Sizes are changed lines, code and tests together. The first piece has to land first, and it is usable on its own by the roles that admit work. The second and third may follow it in either order. The fourth follows the third.

1. **Items say which document they build (about 450).** Rulings 1, 2 and 13: the line and its reading beside the passage lines in `internal/goal`, the `builds` and `builds_ended` fields with their description in the write instructions, the refusal, `yoyo document builds`, and the list in the Lead Product Manager's pass. Tests: a creation that names a planned design without `builds` is refused back, and accepted with an empty list; a link ended and named again counts; a role's own text holding the line is refused.
2. **A document's epics, and Being built now (about 350 to 550).** Rulings 9 to 11. This is the item already admitted (yoyodyne-5a7lt), whose own done list gives its tests. It needs piece 1.
3. **The mark stays right (about 600).** Rulings 3 to 6 and 12: the mark worked out in one function that the page, the tree, the list of documents and its filters all read; the reasons a document is due and their order; the question in the daily pass and its recorded answer; the header landing writing a changed mark; and the line in the check after a landing. Tests, each over fixture records: a planned design whose first piece lands reads partly built with no provider call; one whose last piece lands is due that day and reads built after the answer; one with a piece never admitted stays partly built; a built design given a new piece reads partly built, and built again if that piece is closed without landing; an answer counts for a document outside the open epics.
4. **A word on each passage (about 550).** Rulings 7 and 8: the passage words in the daily pass and its record, the reading, the labels, the counts under the title, and the rows for them in [Dashboard styles](../parts/dashboard-styles.md) and the list of state words. Browser tests at both screen sizes: a built passage and a planned one side by side are told apart in black and white; a passage with no record reads Not known yet; a passage changed after it was built stops reading Built.

Until piece 3 is on main, section 5 of [design document upkeep](design-document-upkeep.md) holds as it reads: the header landing writes a mark only where there is none. Until piece 4 is, section 7 of [the owner document page design](document-tree-as-the-specification.md) holds as it reads: a passage not selected shows four marks, and this word becomes the fifth. Each design is revised when its piece lands.

## Restarts, and builds of different ages

Links are in the tracker's notes and answers in the record of document checks, both only ever added to. Marks, words, epics and counts are worked out on every read, so a restart loses nothing, and a turn cut off by one leaves the document due. The new kind of line in the record of document checks has a version of its own, as the owner's judgments have, so a build from before it skips the line. No header gains a field.

## What a reviewer can check

- No document whose recorded pieces have all landed goes more than a day reading Planned or Partly built without having been read against the code, unless the weekly budget is spent.
- No mark becomes Built only because items closed.
- On a document partly built, no agreed passage is without a word, and none reads Built without saying what that rests on.
- An epic is shown on a document only where a line in an item's notes ties them.

## What was considered and not chosen

- **Matching an item to its design by its wording.** It is how the four wrong marks were found, and it cannot tell building a design from mentioning it.
- **Listing the pieces in the document's header.** The items do not exist when a design is written, so every admission would need a second revision of the document.
- **Marking a document built as soon as its last item closes.** It is wrong for every design with a piece nobody has admitted yet, and the mistake would then read as a fact.
- **Putting every mark in question to the document's owner.** It spends the architect's pass on a question the daily pass already has a turn, a budget and a record for.
- **Landing each corrected mark by itself.** It would add a document landing for most design pieces, and epic mode would refuse some of them. The recorded answer is shown at once and the header catches up within the week.
- **Asking a role to mark passages by hand.** The records settle some passages and the daily pass reads the rest.
- **Showing Not known yet for everything the records do not settle, and stopping there.** Most passages have no recorded work today, so a built passage and a planned one would look the same, which is what the operator asked to end.
- **A line on the epic naming its document.** An epic's work may serve several documents, and its items already say which.