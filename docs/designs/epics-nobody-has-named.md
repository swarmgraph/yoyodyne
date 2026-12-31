---
id: epics-nobody-has-named
kind: design
title: 'An epic nobody has named, on a document''s page: which item counts as one, and where its state and count come from'
supports:
    - v1-goals
built: proposed
parent: what-is-built-and-what-is-wanted
passages:
    - id: p0.1
      at: the-ruling/1
      words: One answer says whether an item is an
      changed: 0
    - id: p0.2
      at: the-ruling/2
      words: The question is asked, once for each item.
      changed: 0
    - id: p0.3
      at: the-ruling/3
      words: Which epic is shown for an item that
      changed: 0
    - id: p0.4
      at: the-ruling/4
      words: The state of an epic nobody has named
      changed: 0
    - id: p0.5
      at: the-ruling/5
      words: One count, the same before and after naming.
      changed: 0
    - id: p0.6
      at: the-ruling/6
      words: Where the line stands. Named epics come first,
      changed: 0
    - id: p0.7
      at: the-ruling/7
      words: The link opens the epic's own details, the
      changed: 0
    - id: p0.8
      at: the-ruling/8
      words: With epic mode off, no epic is open,
      changed: 0
    - id: p0.9
      at: the-ruling/9
      words: What could not be read is said. Where
      changed: 0
    - id: p0.10
      at: the-ruling/10
      words: The list of epics, its cards, and what
      changed: 0
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-31T07:38:32.645793Z
    reason: A document's page shows only epics the operator has named, so the design for the workflow picture, which is his own example, shows none (yoyodyne-70dbx). This rules which item counts as an epic when nobody has named it, where its state and count come from, and how the count stays the same when it is named. The code was read on main at b6c0d75b6 and, for the epic lines themselves, on the change for yoyodyne-5a7lt at 312f768f4, which is not on main yet. No test was run.
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-31T07:38:32.645793Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 372, for document-372.1 under the automatic approval policy
---
# An epic nobody has named, on a document's page

Part of: overview > documents > design-document-upkeep > what-is-built-and-what-is-wanted

## What this is for

On December 30, 2026 the operator said: "If there's an epic attached to a document, that too should be clearly called out." The example is the design for the workflow picture, which should read: Epic: A picture of the workflow, drawn from the configuration. Not started. 0 of 7 pieces landed.

That epic (yoyodyne-7i1g6) has not been named with `yoyo epic start`. The change that puts epics on a document's page (yoyodyne-5a7lt) takes them from the list of epics, which holds only named ones, so the operator's own example would show nothing. This design answers the two questions left open on the follow-up (yoyodyne-70dbx): which item counts as an epic when nobody has named one, and where its state and its count come from.

The Lead Product Manager decided what the reader sees, on that item. Those decisions are followed here. This design serves the goal that the approved document tree is the product's specification.

It sits under [what is built and what is only wanted](what-is-built-and-what-is-wanted.md), whose rulings 10 and 11 say what belongs to a document and what is shown of its epics. It adds to them and changes one thing in ruling 11, the count of a named epic, as ruling 5 below says.

## What exists today

Read on main at b6c0d75b6. What the page shows of epics was read on the change for yoyodyne-5a7lt at 312f768f4, which was not on main when this was written.

- An item belongs to a document when a line in its notes says it builds the document or serves one of its agreed passages. The page then shows each named epic holding that item (`internal/readmodel/documentepics.go`).
- A named epic's pieces are the items in the operator's record. Naming one records every item below it that is not closed, however far down (`UnfinishedBelow` in `internal/beads/ancestorwait.go`), and later the pieces that joined. A piece counts as landed once its item is closed (`count` in `internal/readmodel/epics.go`).
- So a piece that closed before the epic was named is in no count of it, and its item is in no named epic.
- **No record tells an epic from a general heading.** The workflow picture's epic and the heading Documents and architect rulings (yoyodyne-ifd.437) are both of type feature, both are carried in the development manager's conversation, and both have items under them that build documents. The epic's notes say `Builds no document`, rightly: its pieces build the design and it changes nothing itself.

## The ruling

1. **One answer says whether an item is an epic.** It is a line in the item's notes, `Counts as an epic` or `Does not count as an epic`. The harness adds it, never rewrites it, and the newest one decides. It says nothing about which documents the item builds, and nothing about what may start.
   - **The field.** The tracker block's `create` and `serves` actions take `epic`, which is true or false. A `serves` may give it alone. Giving the answer the item already has adds nothing.
   - **Who gives it.** The Lead Product Manager, and the development manager. A program manager's creation that gives it is refused, saying who may.
   - **What it means.** An epic is work with one outcome, which is finished when its pieces are. A general heading only collects work of one kind and is never finished. Text a role supplies that holds either line is refused, as for the lines about building a document.
2. **The question is asked, once for each item.** An item is on the list that `yoyo document builds` prints, and that the Lead Product Manager's pass is handed, when all of these hold:
   - it is not closed;
   - it is not one a developer run carries out;
   - an item below it, however far down, belongs to a document;
   - the operator has never named it as an epic;
   - it has neither line.

   Its entry says what is asked and gives both answers. It counts within the same 20 shown at a time and stands among the unfinished items in the order the list already has. An item that is also on the list for a document it names has one entry, with both questions. Until it is answered no epic is shown for it, and nothing on the document's page guesses.
3. **Which epic is shown for an item that belongs to a document.**
   - Where a named epic holds the item, that epic and no other. The operator's choice of where work is done comes ahead of where it is filed.
   - A piece that closed before the epic above it was named is shown under that epic too, as one of the earlier pieces ruling 5 describes. Without this, naming an epic would take its line off a document whose only piece had already landed.
   - Otherwise, the nearest item above it that counts as an epic and has not been named. Nearest, because an epic may hold smaller ones, and the smallest says most about this document.
   - Otherwise none. That includes an open item filed under a named epic that never joined it: it is not part of what the operator named, so no line says it is.
4. **The state of an epic nobody has named is one of three words.** They are worked out from the states of its pieces in the same reading, by the test the page already uses for whether a piece has started:
   - **Not started**, where no piece is closed, being worked on, stopped, or approved and waiting to merge;
   - **Started**, where one is;
   - **Closed**, where the epic's own item is closed, whatever its pieces did.

   None of the three is drawn like Working, which is a named epic's word and means that the factory may take its pieces up. Where the epic stands in the order of work has no bearing on its state. Where the states could not be read, the line says that where it stands could not be worked out, as it does for a named epic.
5. **One count, the same before and after naming.** One function counts for both kinds, and the line says `1 of 7 pieces landed`.
   - **For an epic nobody has named,** its pieces are the items below it, however far down, leaving out two kinds: an item another epic the operator named holds, and an item a role carried in its conversation that has since closed. The second kind is the design written before the building starts. It is why the workflow picture reads 0 of 7 and not 1 of 8.
   - **For a named epic,** its pieces are those the list of epics counts, and the earlier pieces: items below it that closed before it was named, leaving out the same two kinds. Where there are any, the line says so: `1 of 7 pieces landed, 1 of them before it was named`. Its card on the main page then says 0 of 6, and those words are the reason a reader can see for the difference.
   - Naming records exactly the items below the epic that are not closed, and the rest are the earlier pieces. So the two counts are equal at the moment of naming, whichever pieces had landed. Afterwards they move only when a piece closes, joins or is taken out.
   - An open item a role carries in its conversation is counted until it closes, because naming would make it a member. When it closes before the epic is named it leaves the count.
   - An epic the operator ended and named again is counted from the latest naming, as the list of epics does.
   - Landed keeps the meaning it has in the list of epics: the piece's item is closed. A piece closed with nothing merged counts in both.
6. **Where the line stands.** Named epics come first, in the order they have now. After them come those nobody has named: started, then not started, then closed. Within each, by title. The shortening past two counts both kinds together. The line has the same form and the same words around it, and nothing on it says that the epic has not been named.
7. **The link opens the epic's own details,** the card of its work item on the main page, at the address the page already uses for a named epic that has ended. It never leads to the list of epics, where an epic nobody has named has no place. Coming back returns to the same place in the document, by the way that is already there.
8. **With epic mode off,** no epic is open, and today no line is shown at all. From here on every epic is shown as one nobody has named. One the operator named earlier needs no answer, and its pieces are the items his record holds for it with those below it.
9. **What could not be read is said.** Where the record of named epics cannot be read, which epic holds an item is not known, so the page shows no epic and says why. Where the tracker cannot be read, it says so as it does now.

The list of epics, its cards, and what may start do not change. [The epic mode design](epic-mode-design.md) says that membership is the operator's record and never the tracker's links. That still holds: the items below an epic decide only what a document's page says.

## Restarts, records and who acts

The answer is in the tracker's notes, only ever added to. Everything else is worked out at each reading, so a restart loses nothing. An older build shows only named epics and ignores the new lines.

**No older record has to be mended.** Every open grouping above work that belongs to a document comes onto the list by itself. The Lead Product Manager can answer sooner with `serves`, and does so first for the workflow picture (yoyodyne-7i1g6), so that the operator's own example is right on the day this lands. A grouping that closed without an answer shows no line. Either role may still give one.

**The ruling on new waiting records.** This adds one more reason to be on an existing list, and no store, schedule or list. None of the four lists in [the design for fewer lifecycle states](fewer-lifecycle-states.md) fits it, because nothing failed and nothing is held back by it. It is bounded: there is one question for each grouping, and one answer takes it off for good.

## Build piece

One piece (yoyodyne-70dbx), about 450 to 600 changed lines. It follows yoyodyne-5a7lt, whose code it extends. The item expected about 300 lines; the answer and the asking are the difference. They are not split off, because without them no epic could be shown, and by themselves they would show nothing.

It is built in:

- `internal/goal/builds.go`, beside the lines it resembles, for the two new lines;
- `internal/chat`, for the field, its description to the two roles, and the refusals;
- `internal/readmodel/unansweredbuilds.go`, for the question;
- `internal/readmodel/documentepics.go`, for which epic, its state and the one count;
- `internal/dashboard/assets`, for the three words, and `internal/dashboard/fixtureserver` with the browser tests.

The same change corrects the guide on reading a document's page, the guide on keeping documents true where it describes `yoyo document builds`, and the list of state words and parts.

## What a reviewer can check

- A document whose work is under an epic marked as one, not named, with seven pieces not started and its design closed, reads Not started and 0 of 7 pieces landed.
- With one piece landed it reads Started and 1 of 7. After it is named it reads 1 of 7, 1 of them before it was named, while its card says 0 of 6.
- A document whose only recorded piece landed before the epic was named still shows that epic after the naming.
- A heading marked as not an epic adds no line. Neither does a grouping nobody has answered for, and that one is on the list.
- An answered grouping is not on the list again. One the operator has named, one a developer run carries out, and one with no document's work below it never are.
- The newest answer decides, a program manager's creation with the field is refused, and a role's own text holding either line is refused.
- An item under an epic nobody has named that a named epic holds shows the named one alone. A document with an item of each kind shows both, the named one first.
- An epic inside another shows the inner one.
- No epic nobody has named ever reads Working or is drawn like it, however high its place in the order.
- The link opens the item's card and coming back returns to the same place, by keyboard and at 390 pixels wide.
- With epic mode off, an epic named earlier and one nobody named both show a line.
- The list of epics says the same before and after this change, over the same records.

## What the design above this one says until this lands

Ruling 11 of [what is built and what is only wanted](what-is-built-and-what-is-wanted.md) says that a document's epics have the state and the count the list of epics gives, and its ruling 15 gives the only way onto the Lead Product Manager's list. Both hold as they read until this is built. The architect revises them then. For this piece, build from this design where the two differ.

The delivery panel beside a passage still lists named epics only, as [delivery made real](delivery-made-real.md) says. It answers another question, and this item does not change it.

## What was considered and not chosen

- **The item's type in the tracker.** Both kinds are features today, and the type is what the harness reads to tell a bug from other work.
- **Taking every item with items below it as an epic.** The general headings would show on nearly every document.
- **Working it out from the documents the pieces build,** such as all of them building one. An epic may build several documents, and a heading with one such item under it would pass. That is a guess, and the Lead Product Manager ruled guessing out.
- **Taking an epic to be an item that itself says it builds a document.** The workflow picture's epic truthfully says it builds none.
- **Counting the finished design as a piece.** The epic would read Started before any building had begun.
- **Leaving the count of a named epic as its card has it.** Naming an epic with a landed piece would turn 1 of 7 into 0 of 6 with no reason in sight.
- **Changing the count on the card as well.** The Lead Product Manager decided that the list of epics does not change.
- **Saying on the line that the epic has not been named.** The Lead Product Manager decided that the two kinds look the same, and the state already says whether anything has started.